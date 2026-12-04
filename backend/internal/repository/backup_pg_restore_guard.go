package repository

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode"
)

const (
	pgRestoreOutputMaxBytes  = 2 << 20
	pgRestoreMaxSQLLineBytes = 64 * 1024 * 1024
)

func readRestoreSQLLineLimited(r *bufio.Reader, maxBytes int) (string, error) {
	if maxBytes <= 0 {
		maxBytes = pgRestoreMaxSQLLineBytes
	}
	var buf []byte
	for {
		frag, err := r.ReadSlice('\n')
		if len(buf)+len(frag) > maxBytes {
			return "", fmt.Errorf("restore SQL line exceeds %d bytes limit (not allowed)", maxBytes)
		}
		if len(frag) > 0 {
			if err != bufio.ErrBufferFull && len(buf) == 0 {
				return string(frag), err
			}
			buf = append(buf, frag...)
		}
		if err != bufio.ErrBufferFull {
			return string(buf), err
		}
	}
}

func streamSafeRestoreSQL(data io.Reader, dst io.Writer, onReject func(), ignoreBrokenPipe bool) (scanErr error, readErr error) {
	r := bufio.NewReader(data)
	scanner := &restoreSQLScanner{}
	firstLine := true
	for {
		line, err := readRestoreSQLLineLimited(r, pgRestoreMaxSQLLineBytes)
		if len(line) > 0 {
			scanLine := line
			if firstLine {
				firstLine = false
				scanLine = strings.TrimPrefix(scanLine, "\xef\xbb\xbf")
			}
			if sErr := scanner.scanLine(scanLine); sErr != nil {
				if onReject != nil {
					onReject()
				}
				return sErr, nil
			}
			if _, writeErr := io.WriteString(dst, scanLine); writeErr != nil {
				if ignoreBrokenPipe || errors.Is(writeErr, io.ErrClosedPipe) {
					return nil, nil
				}
				return nil, writeErr
			}
		}
		if err != nil {
			if err != io.EOF {
				if onReject != nil {
					onReject()
				}
				return nil, err
			}
			if finalizeErr := scanner.finalize(); finalizeErr != nil {
				if onReject != nil {
					onReject()
				}
				return finalizeErr, nil
			}
			return nil, nil
		}
	}
}

type restoreSQLLexState int

const (
	restoreLexSQL restoreSQLLexState = iota
	restoreLexBlockComment
	restoreLexSingleQuote
	restoreLexEscapeQuote
	restoreLexDoubleQuote
	restoreLexDollarQuote
	restoreLexCopyData
)

type restoreCopyPhase int

const (
	restoreCopyNone restoreCopyPhase = iota
	restoreCopyInit
	restoreCopyFrom
	restoreCopyFromStdin
	restoreCopyTo
)

type restoreSetConfigState int

const (
	restoreSetConfigNone restoreSetConfigState = iota
	restoreSetConfigExpectOpenParen
	restoreSetConfigExpectFirstArg
	restoreSetConfigExpectComma
)

type restoreSQLScanner struct {
	state                   restoreSQLLexState
	blockCommentDepth       int
	escapeNext              bool
	singleQuoteOddBackslash bool
	afterEscapeQuote        bool
	escapeQuoteSawEOL       bool
	dollarTag               string
	restrictKey             string

	// Current top-level statement state (reset at each top-level ';').
	stmtStarted                  bool
	stmtFirstWord                string
	parenDepth                   int
	copyPhase                    restoreCopyPhase
	pendingCopyIn                bool
	stmtMentionsStdStrings       bool
	stmtHasUnicodeIdent          bool
	stmtTokens                   []string
	stmtTopTokens                []string
	stmtCreatePrevTop            string
	stmtCreateHasSecurityDefiner bool
	stmtCreateBlockedLang        string
	stmtCreateHasUnsafeBody      error
	stmtAlterPrevTop             string
	stmtAlterHasSecurityDefiner  bool
	prevIdentKind                restoreTokenKind
	prevIdentValue               string
	insideRoutineBody            bool
	pendingBodyDo                bool

	// Capturing current quoted literal/identifier when needed for policy checks.
	captureBuf       strings.Builder
	capturing        bool
	captureTruncated bool
	captureKind      restoreTokenKind
	captureIsDollar  bool

	// Full routine body capture (capped at 1 MiB) for CREATE FUNCTION/PROCEDURE checks.
	routineBodyBuf      strings.Builder
	capturingBody       bool
	routineBodyOverflow bool

	// Tracks top-level set_config(...) first argument to block obfuscated
	// set_config('standard_conforming_strings', ...) downgrades.
	setConfigState       restoreSetConfigState
	setConfigParen       int
	setConfigUnicodeCall bool
}

type restoreTokenKind int

const (
	restoreTokIdent restoreTokenKind = iota
	restoreTokQuotedIdent
	restoreTokUnicodeQuotedIdent
	restoreTokPlainString
	restoreTokString
	restoreTokOther
)

func (s *restoreSQLScanner) resetStatement() {
	s.stmtStarted = false
	s.stmtFirstWord = ""
	s.parenDepth = 0
	s.copyPhase = restoreCopyNone
	s.stmtMentionsStdStrings = false
	s.stmtHasUnicodeIdent = false
	s.stmtTokens = s.stmtTokens[:0]
	s.stmtTopTokens = s.stmtTopTokens[:0]
	s.stmtCreatePrevTop = ""
	s.stmtCreateHasSecurityDefiner = false
	s.stmtCreateBlockedLang = ""
	s.stmtCreateHasUnsafeBody = nil
	s.stmtAlterPrevTop = ""
	s.stmtAlterHasSecurityDefiner = false
	s.prevIdentKind = restoreTokOther
	s.prevIdentValue = ""
	s.pendingBodyDo = false
	s.captureIsDollar = false
	s.capturingBody = false
	s.routineBodyOverflow = false
	s.routineBodyBuf.Reset()
	s.setConfigState = restoreSetConfigNone
	s.setConfigParen = 0
	s.setConfigUnicodeCall = false
	s.afterEscapeQuote = false
	s.escapeQuoteSawEOL = false
}

func (s *restoreSQLScanner) finalize() error {
	if s.stmtStarted {
		if err := s.validateStatementEnd(); err != nil {
			return err
		}
	}
	return nil
}

func (s *restoreSQLScanner) scanLine(line string) error {
	if strings.IndexByte(line, 0) >= 0 {
		return errors.New("NUL byte in backup SQL is not allowed")
	}

	if s.state == restoreLexCopyData {
		trimmedEOL := strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if trimmedEOL == `\.` {
			s.state = restoreLexSQL
			s.resetStatement()
		}
		return nil
	}

	// PostgreSQL 17.6+ / 18 pg_dump wraps plain dumps in standalone
	// \restrict <alnum-key> ... \unrestrict <same-alnum-key> lines.
	if s.state == restoreLexSQL && !s.stmtStarted && !s.pendingCopyIn {
		if cmd, key, ok := parseStandaloneRestrictCommand(line); ok {
			switch cmd {
			case "restrict":
				if s.restrictKey != "" {
					return errors.New("nested psql meta-command \\restrict is not allowed")
				}
				s.restrictKey = key
				return nil
			case "unrestrict":
				if s.restrictKey == "" || s.restrictKey != key {
					return errors.New("unmatched psql meta-command \\unrestrict is not allowed")
				}
				s.restrictKey = ""
				return nil
			}
		}
	}

	for i := 0; i < len(line); {
		switch s.state {
		case restoreLexBlockComment:
			if i+1 < len(line) && line[i] == '/' && line[i+1] == '*' {
				s.blockCommentDepth++
				i += 2
			} else if i+1 < len(line) && line[i] == '*' && line[i+1] == '/' {
				s.blockCommentDepth--
				i += 2
				if s.blockCommentDepth == 0 {
					s.state = restoreLexSQL
				}
			} else {
				i++
			}

		case restoreLexSingleQuote:
			if line[i] == '\'' {
				// Reject an odd run of backslashes immediately before a quote
				// inside a plain '...' literal: that is the exact sequence
				// where standard_conforming_strings=on vs off diverges in psql.
				if s.singleQuoteOddBackslash {
					return errors.New("backslash before quote in plain string literal is not allowed")
				}
				if i+1 < len(line) && line[i+1] == '\'' {
					if s.capturing {
						s.appendCapture('\'')
					}
					i += 2
				} else {
					s.state = restoreLexSQL
					s.singleQuoteOddBackslash = false
					i++
					if err := s.finishCapturedToken(); err != nil {
						return err
					}
				}
			} else {
				if line[i] == '\\' {
					s.singleQuoteOddBackslash = !s.singleQuoteOddBackslash
				} else {
					s.singleQuoteOddBackslash = false
				}
				if s.capturing {
					s.appendCapture(line[i])
				}
				i++
			}

		case restoreLexEscapeQuote:
			if s.escapeNext {
				s.escapeNext = false
				if s.capturing {
					s.appendCapture(line[i])
				}
				i++
			} else if line[i] == '\\' {
				s.escapeNext = true
				i++
			} else if line[i] == '\'' {
				if i+1 < len(line) && line[i+1] == '\'' {
					if s.capturing {
						s.appendCapture('\'')
					}
					i += 2
				} else {
					s.state = restoreLexSQL
					i++
					if err := s.finishCapturedToken(); err != nil {
						return err
					}
					// In PostgreSQL psqlscan.l, <xe>{quote}{quotecontinue}
					// continues escape-string mode across whitespace/comments
					// containing a CR/LF followed by another single quote.
					s.afterEscapeQuote = true
					s.escapeQuoteSawEOL = false
				}
			} else {
				if s.capturing {
					s.appendCapture(line[i])
				}
				i++
			}

		case restoreLexDoubleQuote:
			if line[i] == '"' {
				if i+1 < len(line) && line[i+1] == '"' {
					if s.capturing {
						s.appendCapture('"')
					}
					i += 2
				} else {
					s.state = restoreLexSQL
					i++
					if err := s.finishCapturedToken(); err != nil {
						return err
					}
				}
			} else {
				if s.capturing {
					s.appendCapture(line[i])
				}
				i++
			}

		case restoreLexDollarQuote:
			if strings.HasPrefix(line[i:], s.dollarTag) {
				i += len(s.dollarTag)
				s.dollarTag = ""
				s.state = restoreLexSQL
				if err := s.finishCapturedToken(); err != nil {
					return err
				}
			} else {
				if s.capturing {
					s.appendCapture(line[i])
				}
				i++
			}

		case restoreLexSQL:
			b := line[i]
			if isASCIIWhitespace(b) {
				if s.afterEscapeQuote && (b == '\n' || b == '\r') {
					s.escapeQuoteSawEOL = true
				}
				i++
				continue
			}
			// Line comment: in PostgreSQL psqlscan.l ("--"[^\r\n]*), either CR
			// or LF ends the comment. Never skip past an embedded bare '\r'.
			if b == '-' && i+1 < len(line) && line[i+1] == '-' {
				i += 2
				for i < len(line) && line[i] != '\r' && line[i] != '\n' {
					i++
				}
				continue
			}
			// Nested block comment.
			if b == '/' && i+1 < len(line) && line[i+1] == '*' {
				s.afterEscapeQuote = false
				s.escapeQuoteSawEOL = false
				s.state = restoreLexBlockComment
				s.blockCommentDepth = 1
				i += 2
				continue
			}
			// Fail-closed: reject ANY psql backslash meta-command in SQL mode,
			// whether at line start, without spaces (\!id, \o|cmd), or inline.
			if b == '\\' {
				cmd := extractPSQLMetaCommandName(line[i:])
				if cmd == "" {
					return errors.New("psql meta-command is not allowed")
				}
				return fmt.Errorf("psql meta-command \\%s is not allowed", cmd)
			}
			// Nothing except whitespace/comments may follow COPY ... FROM stdin;
			// on the same line (psql would execute trailing tokens after \.).
			if s.pendingCopyIn {
				return errors.New("unexpected token after COPY FROM stdin on the same line is not allowed")
			}

			// Escape-string literal continuation across CR/LF (<xe>{quote}{quotecontinue}).
			if b == '\'' && s.afterEscapeQuote && s.escapeQuoteSawEOL {
				s.afterEscapeQuote = false
				s.escapeQuoteSawEOL = false
				i++
				s.state = restoreLexEscapeQuote
				s.escapeNext = false
				s.startCapture(restoreTokString)
				if err := s.onStringStart(); err != nil {
					return err
				}
				continue
			}

			s.afterEscapeQuote = false
			s.escapeQuoteSawEOL = false

			// Identifier / keyword, E'...' escape string, or U&'...' / U&"..." Unicode literal.
			if isPGIdentStart(b) {
				start := i
				i++
				for i < len(line) && isPGIdentCont(line[i]) {
					i++
				}
				ident := line[start:i]
				if (ident == "E" || ident == "e") && i < len(line) && line[i] == '\'' {
					i++
					s.state = restoreLexEscapeQuote
					s.escapeNext = false
					s.startCapture(restoreTokString)
					if err := s.onStringStart(); err != nil {
						return err
					}
					continue
				}
				if (ident == "U" || ident == "u") && i+1 < len(line) && line[i] == '&' {
					if line[i+1] == '"' {
						i += 2
						s.state = restoreLexDoubleQuote
						s.startCapture(restoreTokUnicodeQuotedIdent)
						continue
					}
					if line[i+1] == '\'' {
						i += 2
						s.state = restoreLexSingleQuote
						s.singleQuoteOddBackslash = false
						s.startCapture(restoreTokString)
						if err := s.onStringStart(); err != nil {
							return err
						}
						continue
					}
				}
				if err := s.onSQLToken(restoreTokIdent, strings.ToLower(ident)); err != nil {
					return err
				}
				continue
			}

			if b == '\'' {
				i++
				s.state = restoreLexSingleQuote
				s.singleQuoteOddBackslash = false
				s.startCapture(restoreTokPlainString)
				if err := s.onStringStart(); err != nil {
					return err
				}
				continue
			}

			if b == '"' {
				i++
				s.state = restoreLexDoubleQuote
				s.startCapture(restoreTokQuotedIdent)
				continue
			}

			if b == '$' {
				if tag, ok := parseDollarQuoteTag(line[i:]); ok {
					s.dollarTag = tag
					s.state = restoreLexDollarQuote
					s.startCapture(restoreTokString)
					s.captureIsDollar = true
					i += len(tag)
					if err := s.onStringStart(); err != nil {
						return err
					}
					continue
				}
				i++
				if err := s.onSQLToken(restoreTokOther, "$"); err != nil {
					return err
				}
				continue
			}

			if b == '(' {
				i++
				s.parenDepth++
				if err := s.onSQLToken(restoreTokOther, "("); err != nil {
					return err
				}
				continue
			}

			if b == ')' {
				i++
				if s.parenDepth > 0 {
					s.parenDepth--
				}
				if err := s.onSQLToken(restoreTokOther, ")"); err != nil {
					return err
				}
				continue
			}

			if b == ';' {
				i++
				if err := s.validateStatementEnd(); err != nil {
					return err
				}
				isCopyStdin := s.stmtFirstWord == "copy" && s.copyPhase == restoreCopyFromStdin && s.parenDepth == 0
				s.resetStatement()
				if isCopyStdin {
					s.pendingCopyIn = true
				}
				continue
			}

			// Numeric literals (including leading-dot decimals like .5e, hex/oct/bin
			// like 0x1e, underscored numbers like 1_0e, and realfail/numeric_junk
			// like 0e/1.e) without consuming `..` range operators so a trailing `e'`
			// can never diverge from PostgreSQL's psqlscan.l into E'...'.
			if (b >= '0' && b <= '9') || (b == '.' && i+1 < len(line) && line[i+1] >= '0' && line[i+1] <= '9') {
				start := i
				hasDot := b == '.'
				i++
				for i < len(line) {
					c := line[i]
					if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c >= 0x80 {
						i++
						continue
					}
					if c == '.' && !hasDot && (i+1 >= len(line) || line[i+1] != '.') {
						hasDot = true
						i++
						continue
					}
					break
				}
				if err := s.onSQLToken(restoreTokOther, line[start:i]); err != nil {
					return err
				}
				continue
			}

			i++
			if err := s.onSQLToken(restoreTokOther, string(b)); err != nil {
				return err
			}
		}
	}

	if s.pendingCopyIn {
		if s.state != restoreLexSQL {
			return errors.New("unclosed block comment after COPY FROM stdin is not allowed")
		}
		s.pendingCopyIn = false
		s.state = restoreLexCopyData
	}

	return nil
}

const maxRestoreRoutineBodyBytes = 1 << 20

func (s *restoreSQLScanner) isCreateRoutine() bool {
	if s.stmtFirstWord != "create" || len(s.stmtTopTokens) < 2 {
		return false
	}
	idx := 1
	if idx+1 < len(s.stmtTopTokens) && s.stmtTopTokens[idx] == "or" && s.stmtTopTokens[idx+1] == "replace" {
		idx += 2
	}
	if idx >= len(s.stmtTopTokens) {
		return false
	}
	return s.stmtTopTokens[idx] == "function" || s.stmtTopTokens[idx] == "procedure"
}

func (s *restoreSQLScanner) startCapture(kind restoreTokenKind) {
	s.captureBuf.Reset()
	s.capturing = true
	s.captureTruncated = false
	s.captureKind = kind
	s.captureIsDollar = false
	s.capturingBody = false
	s.routineBodyOverflow = false
	s.routineBodyBuf.Reset()
	if (kind == restoreTokPlainString || kind == restoreTokString) && s.isCreateRoutine() && s.parenDepth == 0 && s.stmtCreatePrevTop == "as" {
		s.capturingBody = true
	}
}

func (s *restoreSQLScanner) appendCapture(b byte) {
	if s.captureBuf.Len() < 64 {
		_ = s.captureBuf.WriteByte(b)
	} else {
		s.captureTruncated = true
	}
	if s.capturingBody {
		if s.routineBodyBuf.Len() < maxRestoreRoutineBodyBytes {
			_ = s.routineBodyBuf.WriteByte(b)
		} else {
			s.routineBodyOverflow = true
		}
	}
}

func (s *restoreSQLScanner) finishCapturedToken() error {
	if !s.capturing {
		return nil
	}
	text := strings.ToLower(s.captureBuf.String())
	kind := s.captureKind
	truncated := s.captureTruncated
	dollarBody := s.captureIsDollar
	capturingBody := s.capturingBody
	bodyOverflow := s.routineBodyOverflow
	var body string
	if capturingBody && !bodyOverflow {
		body = s.routineBodyBuf.String()
	}
	s.capturing = false
	s.captureTruncated = false
	s.captureIsDollar = false
	s.captureBuf.Reset()
	s.capturingBody = false
	s.routineBodyOverflow = false
	s.routineBodyBuf.Reset()
	if capturingBody {
		if bodyOverflow {
			return errors.New("CREATE FUNCTION/PROCEDURE body exceeds safety limit in backup SQL")
		}
		if !dollarBody {
			return errors.New("non-dollar-quoted CREATE FUNCTION/PROCEDURE body in backup SQL is not allowed")
		}
		if err := validateRestoreRoutineBody(body); err != nil {
			s.stmtCreateHasUnsafeBody = err
		}
	}
	return s.onSQLTokenWithTruncated(kind, text, truncated)
}

// validateRestoreRoutineBody lexes a CREATE FUNCTION/PROCEDURE body using the
// same SQL scanner to prevent hiding COPY ... PROGRAM, EXECUTE, blocked
// server-side builtins, or meta-commands inside dollar/single-quoted bodies.
func validateRestoreRoutineBody(body string) error {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return nil
	}
	sub := restoreSQLScanner{insideRoutineBody: true}
	for _, rawLine := range strings.SplitAfter(body, "\n") {
		if rawLine == "" {
			continue
		}
		if err := sub.scanLine(rawLine); err != nil {
			return fmt.Errorf("unsafe SQL inside CREATE FUNCTION/PROCEDURE body: %w", err)
		}
	}
	if err := sub.finalize(); err != nil {
		return fmt.Errorf("unsafe SQL inside CREATE FUNCTION/PROCEDURE body: %w", err)
	}
	return nil
}

func (s *restoreSQLScanner) onStringStart() error {
	if s.stmtFirstWord == "copy" {
		switch s.copyPhase {
		case restoreCopyFrom:
			return errors.New("COPY ... FROM file is not allowed")
		case restoreCopyTo:
			return errors.New("COPY ... TO file is not allowed")
		case restoreCopyFromStdin:
			return errors.New("unexpected token after COPY ... FROM stdin is not allowed")
		}
	}
	return nil
}

func (s *restoreSQLScanner) onSQLToken(kind restoreTokenKind, value string) error {
	return s.onSQLTokenWithTruncated(kind, value, false)
}

func (s *restoreSQLScanner) onSQLTokenWithTruncated(kind restoreTokenKind, value string, truncated bool) error {
	if !s.stmtStarted {
		s.stmtStarted = true
		if kind == restoreTokIdent {
			s.stmtFirstWord = value
			if value == "copy" {
				s.copyPhase = restoreCopyInit
			}
		} else {
			s.stmtFirstWord = "<other>"
		}
	}

	if kind == restoreTokUnicodeQuotedIdent {
		s.stmtHasUnicodeIdent = true
	}

	if (kind == restoreTokIdent || kind == restoreTokQuotedIdent) && value == "standard_conforming_strings" {
		s.stmtMentionsStdStrings = true
	}

	if s.stmtFirstWord == "set" || s.stmtFirstWord == "alter" || s.stmtFirstWord == "reset" {
		if len(s.stmtTokens) < 16 {
			s.stmtTokens = append(s.stmtTokens, value)
		}
	}
	if s.insideRoutineBody && s.pendingBodyDo {
		s.pendingBodyDo = false
		if kind != restoreTokIdent || (value != "nothing" && value != "update") {
			return errors.New("nested DO inside function/procedure body is not allowed")
		}
	}
	if s.insideRoutineBody && kind == restoreTokIdent {
		switch value {
		case "copy":
			return errors.New("COPY statement inside function/procedure body is not allowed")
		case "execute":
			return errors.New("dynamic EXECUTE inside function/procedure body is not allowed")
		case "load":
			return errors.New("LOAD statement inside function/procedure body is not allowed")
		case "create":
			return errors.New("nested CREATE inside function/procedure body is not allowed")
		case "do":
			s.pendingBodyDo = true
		}
	}
	if s.stmtFirstWord == "alter" && s.parenDepth == 0 &&
		(kind == restoreTokIdent || kind == restoreTokQuotedIdent || kind == restoreTokUnicodeQuotedIdent || kind == restoreTokPlainString) {
		if s.stmtAlterPrevTop == "security" && !truncated && value == "definer" {
			s.stmtAlterHasSecurityDefiner = true
		}
		if truncated {
			s.stmtAlterPrevTop = ""
		} else {
			s.stmtAlterPrevTop = value
		}
	}
	if s.stmtFirstWord == "create" && s.parenDepth == 0 {
		switch kind {
		case restoreTokString:
			if s.stmtCreatePrevTop == "language" {
				if value == "" {
					s.stmtCreateBlockedLang = "<string>"
				} else {
					s.stmtCreateBlockedLang = value
				}
			}
			s.stmtCreatePrevTop = ""
		case restoreTokIdent, restoreTokQuotedIdent, restoreTokUnicodeQuotedIdent, restoreTokPlainString:
			if !truncated && len(s.stmtTopTokens) < 64 {
				s.stmtTopTokens = append(s.stmtTopTokens, value)
			}
			// Track routine security/language clauses across the ENTIRE top-level
			// CREATE statement (never truncated by the 64-token header cap).
			if s.stmtCreatePrevTop == "security" && !truncated && value == "definer" {
				s.stmtCreateHasSecurityDefiner = true
			}
			if s.stmtCreatePrevTop == "language" {
				if truncated || (value != "plpgsql" && value != "sql") {
					if value == "" {
						s.stmtCreateBlockedLang = "<empty>"
					} else {
						s.stmtCreateBlockedLang = value
					}
				}
			}
			if truncated {
				s.stmtCreatePrevTop = ""
			} else {
				s.stmtCreatePrevTop = value
			}
		}
	}

	// Guard top-level set_config(...) calls so standard_conforming_strings
	// cannot be toggled off to create a lexer differential with psql.
	// Skip relation-name detection in `COPY [schema.]set_config (col) FROM stdin;`.
	isCopyTargetRelation := s.stmtFirstWord == "copy" && s.copyPhase == restoreCopyInit && s.parenDepth == 0
	if kind == restoreTokOther && value == "(" && !isCopyTargetRelation {
		if s.prevIdentKind == restoreTokUnicodeQuotedIdent {
			return errors.New("unicode-escaped function call is not allowed")
		}
		if (s.prevIdentKind == restoreTokIdent || s.prevIdentKind == restoreTokQuotedIdent) && isBlockedRestoreBuiltinFunc(s.prevIdentValue) {
			return fmt.Errorf("server-side function %s is not allowed", s.prevIdentValue)
		}
	}
	if kind == restoreTokIdent || kind == restoreTokQuotedIdent || kind == restoreTokUnicodeQuotedIdent {
		s.prevIdentKind = kind
		s.prevIdentValue = value
	} else {
		s.prevIdentKind = restoreTokOther
		s.prevIdentValue = ""
	}
	switch s.setConfigState {
	case restoreSetConfigNone:
		if !isCopyTargetRelation {
			if (kind == restoreTokIdent || kind == restoreTokQuotedIdent) && value == "set_config" {
				s.setConfigState = restoreSetConfigExpectOpenParen
				s.setConfigUnicodeCall = false
			} else if kind == restoreTokUnicodeQuotedIdent {
				s.setConfigState = restoreSetConfigExpectOpenParen
				s.setConfigUnicodeCall = true
			}
		}
	case restoreSetConfigExpectOpenParen:
		if kind == restoreTokOther && value == "(" {
			if s.setConfigUnicodeCall {
				return errors.New("unicode-escaped function call is not allowed")
			}
			s.setConfigState = restoreSetConfigExpectFirstArg
			s.setConfigParen = s.parenDepth
		} else {
			s.setConfigState = restoreSetConfigNone
			s.setConfigUnicodeCall = false
		}
	case restoreSetConfigExpectFirstArg:
		if kind != restoreTokPlainString || truncated {
			return errors.New("dynamic set_config parameter name is not allowed")
		}
		if strings.TrimSpace(value) == "standard_conforming_strings" {
			return errors.New("modifying standard_conforming_strings via set_config is not allowed")
		}
		s.setConfigState = restoreSetConfigExpectComma
	case restoreSetConfigExpectComma:
		if kind == restoreTokOther && value == "," && s.parenDepth == s.setConfigParen {
			s.setConfigState = restoreSetConfigNone
		} else {
			return errors.New("computed set_config parameter name is not allowed")
		}
	}

	if s.stmtFirstWord == "copy" {
		switch s.copyPhase {
		case restoreCopyInit:
			if s.parenDepth == 0 && kind == restoreTokIdent {
				switch value {
				case "from":
					s.copyPhase = restoreCopyFrom
				case "to":
					s.copyPhase = restoreCopyTo
				}
			}
		case restoreCopyFrom:
			if kind == restoreTokIdent && value == "program" {
				return errors.New("COPY ... FROM PROGRAM is not allowed")
			}
			if kind == restoreTokIdent && value == "stdin" {
				s.copyPhase = restoreCopyFromStdin
			} else {
				return errors.New("COPY ... FROM source other than stdin is not allowed")
			}
		case restoreCopyTo:
			if kind == restoreTokIdent && value == "program" {
				return errors.New("COPY ... TO PROGRAM is not allowed")
			}
			return errors.New("COPY ... TO is not allowed")
		case restoreCopyFromStdin:
			return errors.New("unexpected clause after COPY ... FROM stdin is not allowed")
		}
	}

	return nil
}

func (s *restoreSQLScanner) validateStatementEnd() error {
	if s.stmtFirstWord == "copy" {
		if s.copyPhase != restoreCopyFromStdin || s.parenDepth != 0 {
			return errors.New("unsupported COPY statement is not allowed")
		}
	}
	if s.stmtFirstWord == "do" {
		return errors.New("anonymous DO block in backup SQL is not allowed")
	}
	if s.stmtFirstWord == "discard" {
		return errors.New("DISCARD statement in backup SQL is not allowed")
	}
	if s.insideRoutineBody && s.pendingBodyDo {
		return errors.New("nested DO inside function/procedure body is not allowed")
	}
	if s.stmtFirstWord == "load" {
		return errors.New("LOAD statement in backup SQL is not allowed")
	}
	if !s.insideRoutineBody && s.stmtFirstWord == "call" {
		return errors.New("CALL statement in backup SQL is not allowed")
	}
	if s.stmtFirstWord == "alter" && len(s.stmtTokens) >= 2 {
		switch s.stmtTokens[1] {
		case "system":
			return errors.New("ALTER SYSTEM statement in backup SQL is not allowed")
		case "function", "procedure", "routine":
			if s.stmtAlterHasSecurityDefiner {
				return errors.New("ALTER FUNCTION/PROCEDURE/ROUTINE SECURITY DEFINER in backup SQL is not allowed")
			}
		}
	}
	if s.stmtFirstWord == "create" {
		if s.stmtHasUnicodeIdent {
			return errors.New("unicode-escaped identifier in CREATE is not allowed")
		}
		if err := validateRestoreCreateStatement(s.stmtTopTokens); err != nil {
			return err
		}
		if s.isCreateRoutine() {
			if s.stmtCreateHasSecurityDefiner {
				return errors.New("SECURITY DEFINER function or procedure in backup SQL is not allowed")
			}
			if s.stmtCreateBlockedLang != "" {
				return fmt.Errorf("CREATE FUNCTION/PROCEDURE with LANGUAGE %s in backup SQL is not allowed", s.stmtCreateBlockedLang)
			}
			if s.stmtCreateHasUnsafeBody != nil {
				return s.stmtCreateHasUnsafeBody
			}
		}
	}
	if s.stmtHasUnicodeIdent && (s.stmtFirstWord == "set" || s.stmtFirstWord == "alter" || s.stmtFirstWord == "reset") {
		return errors.New("unicode-escaped identifier in SET/ALTER/RESET is not allowed")
	}
	if s.stmtFirstWord == "reset" && len(s.stmtTokens) >= 2 {
		if s.stmtTokens[1] == "all" || s.stmtTokens[1] == "standard_conforming_strings" {
			return errors.New("RESET of standard_conforming_strings is not allowed")
		}
	}
	if s.stmtMentionsStdStrings && (s.stmtFirstWord == "set" || s.stmtFirstWord == "alter") {
		if !isSafeSetStandardConformingStringsOn(s.stmtTokens) {
			return errors.New("disabling standard_conforming_strings is not allowed")
		}
	}
	return nil
}

func isBlockedRestoreBuiltinFunc(name string) bool {
	switch name {
	case "pg_read_file",
		"pg_read_binary_file",
		"pg_ls_dir",
		"pg_stat_file",
		"lo_import",
		"lo_export",
		"lo_get",
		"lo_put",
		"pg_execute_server_program",
		"dblink",
		"dblink_exec",
		"dblink_connect",
		"dblink_connect_u",
		"dblink_send_query",
		"dblink_open",
		"query_to_xml",
		"query_to_xml_and_xmlschema",
		"table_to_xml",
		"database_to_xml",
		"schema_to_xml",
		"cursor_to_xml":
		return true
	default:
		return false
	}
}

func isAllowedRestoreExtension(name string) bool {
	switch name {
	case "pg_trgm", "plpgsql", "uuid-ossp", "pgcrypto":
		return true
	default:
		return false
	}
}

func validateRestoreCreateStatement(tokens []string) error {
	if len(tokens) < 2 || tokens[0] != "create" {
		return nil
	}
	idx := 1
	if idx+1 < len(tokens) && tokens[idx] == "or" && tokens[idx+1] == "replace" {
		idx += 2
	}
	if idx >= len(tokens) {
		return nil
	}
	switch tokens[idx] {
	case "event":
		if idx+1 < len(tokens) && tokens[idx+1] == "trigger" {
			return errors.New("CREATE EVENT TRIGGER in backup SQL is not allowed")
		}
	case "foreign":
		if idx+2 < len(tokens) && tokens[idx+1] == "data" && tokens[idx+2] == "wrapper" {
			return errors.New("CREATE FOREIGN DATA WRAPPER in backup SQL is not allowed")
		}
	case "server":
		return errors.New("CREATE SERVER in backup SQL is not allowed")
	case "extension":
		extIdx := idx + 1
		if extIdx+2 < len(tokens) && tokens[extIdx] == "if" && tokens[extIdx+1] == "not" && tokens[extIdx+2] == "exists" {
			extIdx += 3
		}
		if extIdx >= len(tokens) || !isAllowedRestoreExtension(tokens[extIdx]) {
			return errors.New("CREATE EXTENSION outside allowlist in backup SQL is not allowed")
		}
	case "function", "procedure":
		for i := idx + 1; i < len(tokens); i++ {
			if tokens[i] == "security" && i+1 < len(tokens) && tokens[i+1] == "definer" {
				return errors.New("SECURITY DEFINER function or procedure in backup SQL is not allowed")
			}
			if tokens[i] == "language" && i+1 < len(tokens) {
				lang := tokens[i+1]
				if lang != "plpgsql" && lang != "sql" {
					return fmt.Errorf("CREATE FUNCTION/PROCEDURE with LANGUAGE %s in backup SQL is not allowed", lang)
				}
			}
		}
	}
	return nil
}

// isSafeSetStandardConformingStringsOn permits only the canonical pg_dump
// setting `SET [SESSION|LOCAL] standard_conforming_strings (=|TO) on`.
func isSafeSetStandardConformingStringsOn(tokens []string) bool {
	if len(tokens) < 4 || tokens[0] != "set" {
		return false
	}
	idx := 1
	if tokens[idx] == "session" || tokens[idx] == "local" {
		idx++
	}
	if len(tokens) != idx+3 {
		return false
	}
	if tokens[idx] != "standard_conforming_strings" {
		return false
	}
	if tokens[idx+1] != "=" && tokens[idx+1] != "to" {
		return false
	}
	switch tokens[idx+2] {
	case "on", "true", "1":
		return true
	default:
		return false
	}
}

func parseStandaloneRestrictCommand(line string) (cmd, key string, ok bool) {
	trimmed := strings.Trim(strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"), " \t")
	if !strings.HasPrefix(trimmed, `\`) {
		return "", "", false
	}
	rest := trimmed[1:]
	switch {
	case strings.HasPrefix(rest, "restrict"):
		cmd = "restrict"
		rest = rest[len("restrict"):]
	case strings.HasPrefix(rest, "unrestrict"):
		cmd = "unrestrict"
		rest = rest[len("unrestrict"):]
	default:
		return "", "", false
	}
	if len(rest) == 0 || (rest[0] != ' ' && rest[0] != '\t') {
		return "", "", false
	}
	key = strings.TrimLeft(rest, " \t")
	if len(key) == 0 || len(key) > 128 {
		return "", "", false
	}
	for i := 0; i < len(key); i++ {
		if !isRestrictKeyChar(key[i]) {
			return "", "", false
		}
	}
	return cmd, key, true
}

func isRestrictKeyChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '-'
}

func extractPSQLMetaCommandName(s string) string {
	if len(s) < 2 || s[0] != '\\' {
		return ""
	}
	if s[1] == '!' || s[1] == '?' || s[1] == '\\' {
		return s[1:2]
	}
	end := 1
	for end < len(s) {
		b := s[end]
		if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' {
			end++
		} else {
			break
		}
	}
	if end > 1 {
		return strings.ToLower(s[1:end])
	}
	return s[1:2]
}

func parseDollarQuoteTag(s string) (string, bool) {
	if len(s) < 2 || s[0] != '$' {
		return "", false
	}
	if s[1] == '$' {
		return "$$", true
	}
	if !isPGIdentStart(s[1]) {
		return "", false
	}
	for i := 2; i < len(s); i++ {
		if s[i] == '$' {
			return s[:i+1], true
		}
		if !isPGDollarTagCont(s[i]) {
			return "", false
		}
	}
	return "", false
}

func isASCIIWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n' || b == '\f' || b == '\v'
}

func isPGIdentStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b >= 0x80
}

func isPGIdentCont(b byte) bool {
	return isPGIdentStart(b) || (b >= '0' && b <= '9') || b == '$'
}

func isPGDollarTagCont(b byte) bool {
	return isPGIdentStart(b) || (b >= '0' && b <= '9')
}

// pgDumpStderrTailBytes bounds how much of pg_dump's stderr is kept.
const pgDumpStderrTailBytes = 4096

// tailBuffer is an io.Writer that keeps only the last max bytes written to it. It
// is written by the goroutine that os/exec runs for the process and read after
// cmd.Wait has returned, which is when that goroutine is done.
type tailBuffer struct {
	max int
	buf []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if n >= t.max {
		t.buf = append(t.buf[:0], p[n-t.max:]...)
		return n, nil
	}
	if over := len(t.buf) + n - t.max; over > 0 {
		t.buf = append(t.buf[:0], t.buf[over:]...)
	}
	t.buf = append(t.buf, p...)
	return n, nil
}

var (
	// postgres:// and postgresql:// connection URIs carry the password in the user info.
	pgConnectionURI = regexp.MustCompile(`(?i)postgres(?:ql)?://\S+`)
	// libpq key/value connection strings: password=..., sslpassword='...'.
	pgPasswordPair = regexp.MustCompile(`(?i)\b(password|passwd|pwd|sslpassword)\s*=\s*('[^']*'|"[^"]*"|\S+)`)
)

// pgDumpFailureDetail turns captured stderr into one line that is safe to put in an
// error message and in a stored backup record: the configured database password,
// connection URIs and password=... pairs are blanked, control characters dropped.
func pgDumpFailureDetail(raw []byte, password string) string {
	text := strings.ToValidUTF8(string(raw), "")
	if password != "" {
		text = strings.ReplaceAll(text, password, "***")
	}
	text = pgConnectionURI.ReplaceAllString(text, "postgres://***")
	text = pgPasswordPair.ReplaceAllString(text, "$1=***")
	text = strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, text)

	var lines []string
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, " | ")
}

