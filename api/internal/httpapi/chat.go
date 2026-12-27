package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/chat"
	"github.com/tesserix/tiffin-service/api/internal/pii"
)

// pollParams reads the message cursor and how long (seconds, capped) to hold the request open for news.
func (s *Server) pollParams(c *gin.Context, cursor string) (int64, time.Duration, bool) {
	var after int64
	var wait time.Duration
	if v := c.Query(cursor); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			s.fail(c, errors.Join(errBadRequest, errors.New(cursor+" must be a non-negative number")))
			return 0, 0, false
		}
		after = n
	}
	if v := c.Query("wait"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			s.fail(c, errors.Join(errBadRequest, errors.New("wait must be a non-negative number of seconds")))
			return 0, 0, false
		}
		wait = time.Duration(min(n, int(chat.MaxWait/time.Second))) * time.Second
	}
	if s.CognitoID != "" {
		wait = 0
	}
	return after, wait, true
}

type sendBody struct {
	ClientMsgID string `json:"client_msg_id"`
	Body        string `json:"body"`
}

type readBody struct {
	UpTo      int64 `json:"up_to"`
	Delivered bool  `json:"delivered"`
}

func (s *Server) respondSend(c *gin.Context, m chat.Message, dup bool, err error) {
	if err != nil {
		s.fail(c, err)
		return
	}
	code := http.StatusCreated
	if dup {
		code = http.StatusOK
	}
	c.JSON(code, gin.H{"message": m, "duplicate": dup})
}

func (s *Server) chatPoll(c *gin.Context) {
	after, wait, ok := s.pollParams(c, "after")
	if !ok {
		return
	}
	ctx := c.Request.Context()
	th, err := s.Chat.ThreadFor(ctx, claims(c).Sub)
	if err != nil {
		s.fail(c, err)
		return
	}
	ms, err := s.Chat.Messages(ctx, th.ID, after, wait)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		s.fail(c, err)
		return
	}
	if th, err = s.Chat.ThreadFor(ctx, claims(c).Sub); err != nil {
		s.fail(c, err)
		return
	}
	receipt, err := s.Chat.PeerReceipt(ctx, th.ID, chat.Customer)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"thread_id": th.ID, "unread": th.Unread, "messages": orEmpty(ms), "receipt": receipt})
}

func (s *Server) chatSend(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	var in sendBody
	if !bind(c, &in) {
		return
	}
	ctx := c.Request.Context()
	th, err := s.Chat.ThreadFor(ctx, claims(c).Sub)
	if err != nil {
		s.fail(c, err)
		return
	}
	m, dup, err := s.Chat.Send(ctx, th.ID, claims(c).Sub, chat.Customer, in.ClientMsgID, in.Body)
	s.respondSend(c, m, dup, err)
}

func (s *Server) chatRead(c *gin.Context) {
	var in readBody
	if !bind(c, &in) {
		return
	}
	th, err := s.Chat.ThreadFor(c.Request.Context(), claims(c).Sub)
	if err == nil && in.Delivered {
		err = s.Chat.MarkDelivered(c.Request.Context(), th.ID, chat.Customer, in.UpTo)
	} else if err == nil {
		err = s.Chat.MarkRead(c.Request.Context(), th.ID, chat.Customer, in.UpTo)
	}
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) adminChatInbox(c *gin.Context) {
	since, wait, ok := s.pollParams(c, "since")
	if !ok {
		return
	}
	in, err := s.Chat.Inbox(c.Request.Context(), since, wait)
	if err != nil {
		if c.Request.Context().Err() != nil {
			return
		}
		s.fail(c, err)
		return
	}
	for i := range in.Threads {
		in.Threads[i].Name = pii.ShortName(in.Threads[i].Name)
	}
	c.JSON(http.StatusOK, in)
}

func (s *Server) adminChatThread(c *gin.Context) {
	after, wait, ok := s.pollParams(c, "after")
	if !ok {
		return
	}
	ms, err := s.Chat.Messages(c.Request.Context(), c.Param("id"), after, wait)
	if err != nil {
		if c.Request.Context().Err() != nil {
			return
		}
		s.fail(c, err)
		return
	}
	receipt, err := s.Chat.PeerReceipt(c.Request.Context(), c.Param("id"), chat.Owner)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"messages": orEmpty(ms), "receipt": receipt})
}

func (s *Server) adminChatSend(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	var in sendBody
	if !bind(c, &in) {
		return
	}
	m, dup, err := s.Chat.Send(c.Request.Context(), c.Param("id"), claims(c).Sub, chat.Owner, in.ClientMsgID, in.Body)
	s.respondSend(c, m, dup, err)
}

func (s *Server) adminChatRead(c *gin.Context) {
	var in readBody
	if !bind(c, &in) {
		return
	}
	ack := s.Chat.MarkRead
	if in.Delivered {
		ack = s.Chat.MarkDelivered
	}
	if err := ack(c.Request.Context(), c.Param("id"), chat.Owner, in.UpTo); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) transition(accept bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var in struct {
			Ticket int64 `json:"ticket" binding:"required,gt=0"`
		}
		if !bind(c, &in) {
			return
		}
		if err := s.Chat.Transition(c.Request.Context(), c.Param("id"), claims(c).Sub, in.Ticket, accept); err != nil {
			s.fail(c, err)
			return
		}
		c.Status(204)
	}
}
func (s *Server) feed(staff bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		f, err := s.Chat.Feed(c.Request.Context(), claims(c).Sub, staff)
		if err != nil {
			s.fail(c, err)
			return
		}
		c.Header("Cache-Control", "private, no-store")
		c.JSON(200, f)
	}
}
func (s *Server) seen(staff bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var in struct {
			IDs []int64 `json:"ids" binding:"required,max=50"`
		}
		if !bind(c, &in) {
			return
		}
		if err := s.Chat.Seen(c.Request.Context(), claims(c).Sub, staff, in.IDs); err != nil {
			s.fail(c, err)
			return
		}
		c.Status(204)
	}
}

func (s *Server) chatTyping(c *gin.Context) {
	var in struct {
		Typing *bool `json:"typing" binding:"required"`
	}
	if c.Request.Method == http.MethodPost {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256)
		if !bind(c, &in) {
			return
		}
	}
	typing, err := s.Chat.Typing(c.Request.Context(), claims(c).Sub, c.Param("id"), in.Typing)
	if err != nil {
		s.fail(c, err)
		return
	}
	if in.Typing != nil {
		c.Status(204)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(200, gin.H{"typing": typing})
}

func (s *Server) adminChatIdentity(c *gin.Context) {
	name, err := s.Chat.CustomerName(c.Request.Context(), c.Param("id"), claims(c).Sub)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(200, gin.H{"name": name})
}
