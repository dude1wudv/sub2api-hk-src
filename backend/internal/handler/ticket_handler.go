package handler

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/supportticket"
	"github.com/gin-gonic/gin"
)

const (
	ticketActorContext = "support_ticket_actor"
	TicketFormMaxBytes = supportticket.MaxImageBytes + (24 << 10)
)

type TicketHandler struct {
	store *supportticket.Store
}

func NewTicketHandler(db *sql.DB) *TicketHandler {
	return &TicketHandler{store: supportticket.NewStore(db)}
}

func (h *TicketHandler) Scope(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		if !supportticket.Enabled() {
			response.NotFound(c, "Support tickets are disabled")
			c.Abort()
			return
		}
		subject, ok := middleware.GetAuthSubjectFromContext(c)
		if !ok || subject.UserID <= 0 {
			response.Unauthorized(c, "Authentication required")
			c.Abort()
			return
		}
		role, _ := middleware.GetUserRoleFromContext(c)
		if admin && (role != domain.RoleAdmin || adminaccess.RestrictedFromContext(c.Request.Context()) != nil) {
			response.Forbidden(c, "Administrator access required")
			c.Abort()
			return
		}
		c.Set(ticketActorContext, supportticket.Actor{ID: subject.UserID, Admin: admin})
		c.Next()
	}
}

func ticketActor(c *gin.Context) supportticket.Actor {
	actor, ok := c.MustGet(ticketActorContext).(supportticket.Actor)
	if !ok {
		panic("invalid support ticket actor context")
	}
	return actor
}

func ticketNumber(c *gin.Context, raw string) (int64, bool) {
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 1 {
		response.ErrorFrom(c, supportticket.ErrInput)
		return 0, false
	}
	return value, true
}

func (h *TicketHandler) List(c *gin.Context) {
	page, ok := ticketNumber(c, c.DefaultQuery("page", "1"))
	if !ok {
		return
	}
	if page > 10000 {
		response.ErrorFrom(c, supportticket.ErrInput)
		return
	}
	data, err := h.store.List(c.Request.Context(), ticketActor(c), c.Query("status"), int(page))
	if !response.ErrorFrom(c, err) {
		response.Success(c, data)
	}
}

func (h *TicketHandler) UnreadCount(c *gin.Context) {
	count, err := h.store.UnreadCount(c.Request.Context(), ticketActor(c))
	if !response.ErrorFrom(c, err) {
		response.Success(c, gin.H{"count": count})
	}
}

func (h *TicketHandler) Detail(c *gin.Context) {
	id, ok := ticketNumber(c, c.Param("id"))
	if !ok {
		return
	}
	var before int64
	if raw := c.Query("before"); raw != "" {
		before, ok = ticketNumber(c, raw)
		if !ok {
			return
		}
	}
	data, err := h.store.Get(c.Request.Context(), ticketActor(c), id, before)
	if !response.ErrorFrom(c, err) {
		response.Success(c, data)
	}
}

func (h *TicketHandler) MarkRead(c *gin.Context) {
	id, ok := ticketNumber(c, c.Param("id"))
	if !ok {
		return
	}
	var input struct {
		EventID int64 `json:"event_id" binding:"required,min=1"`
	}
	if c.ShouldBindJSON(&input) != nil {
		response.ErrorFrom(c, supportticket.ErrInput)
		return
	}
	if err := h.store.MarkRead(c.Request.Context(), ticketActor(c), id, input.EventID); !response.ErrorFrom(c, err) {
		response.Success(c, nil)
	}
}

func (h *TicketHandler) Create(c *gin.Context) {
	actor := ticketActor(c)
	form, err := readTicketForm(c.Request, true, actor.Admin)
	if response.ErrorFrom(c, err) {
		return
	}
	id, err := h.store.Create(c.Request.Context(), actor, form.userID, form.subject, form.body, form.image)
	if !response.ErrorFrom(c, err) {
		response.Created(c, gin.H{"id": id})
	}
}

func (h *TicketHandler) Reply(c *gin.Context) {
	id, ok := ticketNumber(c, c.Param("id"))
	if !ok {
		return
	}
	form, err := readTicketForm(c.Request, false, false)
	if response.ErrorFrom(c, err) {
		return
	}
	if err := h.store.Reply(c.Request.Context(), ticketActor(c), id, form.body, form.image); !response.ErrorFrom(c, err) {
		response.Success(c, nil)
	}
}

func (h *TicketHandler) SetStatus(c *gin.Context) {
	id, ok := ticketNumber(c, c.Param("id"))
	if !ok {
		return
	}
	var input struct {
		Status string `json:"status"`
	}
	if c.ShouldBindJSON(&input) != nil {
		response.ErrorFrom(c, supportticket.ErrInput)
		return
	}
	if err := h.store.SetStatus(c.Request.Context(), ticketActor(c), id, input.Status); !response.ErrorFrom(c, err) {
		response.Success(c, nil)
	}
}

func (h *TicketHandler) Image(c *gin.Context) {
	id, ok := ticketNumber(c, c.Param("id"))
	if !ok {
		return
	}
	messageID, ok := ticketNumber(c, c.Param("messageID"))
	if !ok {
		return
	}
	image, err := h.store.GetImage(c.Request.Context(), ticketActor(c), id, messageID)
	if response.ErrorFrom(c, err) {
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	c.Data(http.StatusOK, image.ContentType, image.Content)
}

type ticketForm struct {
	userID  int64
	subject string
	body    string
	image   *supportticket.Image
}

func readTicketForm(request *http.Request, create, admin bool) (ticketForm, error) {
	var form ticketForm
	reader, err := request.MultipartReader()
	if err != nil {
		return form, supportticket.ErrInput
	}
	seen := make(map[string]bool, 4)
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return form, supportticket.ErrInput
		}
		name := part.FormName()
		if seen[name] || (name != "image" && part.FileName() != "") {
			return form, supportticket.ErrInput
		}
		seen[name] = true
		switch name {
		case "image":
			form.image, err = supportticket.ReadImage(part)
			if err != nil {
				var sizeError *http.MaxBytesError
				if errors.As(err, &sizeError) {
					return form, supportticket.ErrImageSize
				}
				if errors.Is(err, io.ErrUnexpectedEOF) {
					return form, supportticket.ErrImageFormat
				}
				return form, err
			}
		case "body":
			form.body, err = readTicketText(part, supportticket.MaxBody)
		case "subject":
			if !create {
				return form, supportticket.ErrInput
			}
			form.subject, err = readTicketText(part, supportticket.MaxSubject)
		case "user_id":
			if !admin {
				return form, supportticket.ErrInput
			}
			var raw string
			raw, err = readTicketText(part, 19)
			if err == nil {
				form.userID, err = strconv.ParseInt(raw, 10, 64)
			}
		default:
			return form, supportticket.ErrInput
		}
		if err != nil {
			return form, supportticket.ErrInput
		}
	}
	if (create && form.subject == "") || (admin && form.userID <= 0) || (form.body == "" && form.image == nil) {
		return form, supportticket.ErrInput
	}
	return form, nil
}

func readTicketText(reader io.Reader, maxRunes int) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(reader, int64(utf8.UTFMax*maxRunes+1)))
	if err != nil || len(raw) > utf8.UTFMax*maxRunes || !utf8.Valid(raw) {
		return "", supportticket.ErrInput
	}
	value := strings.TrimSpace(string(raw))
	if utf8.RuneCountInString(value) > maxRunes || strings.IndexByte(value, 0) >= 0 {
		return "", supportticket.ErrInput
	}
	return value, nil
}
