package room

import (
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Message struct {
	Name, Text, Kind string
	At               int64
}

func (s *state) announce(name, kind, text string, now time.Time) {
	s.Messages = append(s.Messages, Message{name, text, kind, now.UnixMilli()})
	if len(s.Messages) > 24 {
		s.Messages = s.Messages[1:]
	}
}

func (s *state) say(m *member, text string, now time.Time) error {
	text = strings.TrimSpace(text)
	if !s.Rules.Chat || text == "" || utf8.RuneCountInString(text) > 100 || strings.IndexFunc(text, unicode.IsControl) >= 0 {
		return errors.New("聊天关闭或消息无效")
	}
	if now.UnixMilli()-m.Spoke < 800 {
		return errors.New("请稍后再发送")
	}
	m.Spoke = now.UnixMilli()
	s.announce(m.Name, "say", text, now)
	return nil
}
