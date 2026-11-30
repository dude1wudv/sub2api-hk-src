package repository

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStreamSafeRestoreSQLGuard(t *testing.T) {
	t.Run("allows standard pg_dump SQL with COPY stdin", func(t *testing.T) {
		sql := "-- PostgreSQL database dump\n" +
			"SET statement_timeout = 0;\n" +
			"COPY public.users (id, email) FROM stdin;\n" +
			"1\tuser\\!@example.com\n" +
			"\\.\n" +
			"SELECT 1;\n"
		var out bytes.Buffer
		scanErr, readErr := streamSafeRestoreSQL(strings.NewReader(sql), &out, nil, false)
		require.NoError(t, scanErr)
		require.NoError(t, readErr)
		require.Equal(t, sql, out.String())
	})

	t.Run("blocks psql shell meta-command", func(t *testing.T) {
		sql := "SELECT 1;\n\\! id\n"
		rejected := false
		var out bytes.Buffer
		scanErr, readErr := streamSafeRestoreSQL(strings.NewReader(sql), &out, func() { rejected = true }, false)
		require.Error(t, scanErr)
		require.NoError(t, readErr)
		require.True(t, rejected)
	})

	t.Run("blocks server-side COPY FROM PROGRAM", func(t *testing.T) {
		sql := "COPY t FROM PROGRAM 'cat /etc/passwd';\n"
		var out bytes.Buffer
		scanErr, readErr := streamSafeRestoreSQL(strings.NewReader(sql), &out, nil, false)
		require.Error(t, scanErr)
		require.NoError(t, readErr)
	})

	t.Run("blocks standard_conforming_strings downgrade", func(t *testing.T) {
		sql := "SET standard_conforming_strings = off;\n"
		var out bytes.Buffer
		scanErr, readErr := streamSafeRestoreSQL(strings.NewReader(sql), &out, nil, false)
		require.Error(t, scanErr)
		require.NoError(t, readErr)
	})
}
