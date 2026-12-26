package bot

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/go-redis/redis/v9"

	"gitlab.com/tehidev/go/tbot"

	"github.com/shimin/duorooms_bot/internal/repo"
)

func newStorage(ctx context.Context, rdb *redis.Client, db repo.DB) *Storage {
	return &Storage{Client: rdb, ctx: ctx, db: db}
}

type Storage struct {
	*redis.Client
	ctx context.Context

	db repo.DB
}

func (s *Storage) Migrate() error {
	return nil
}

// Referrals

type referralMessage struct {
	ChatID int64
	MsgID  int64
}

func (s *Storage) GetReferralMessage(token string) (*referralMessage, error) {
	val, err := s.Get(s.ctx, "tbot:referral:"+token).Result()
	if err != nil {
		return nil, err
	}
	var msg referralMessage
	if err = json.Unmarshal([]byte(val), &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

func (s *Storage) PutReferralMessage(token string, chatID, msgID int64) error {
	data, err := json.Marshal(referralMessage{ChatID: chatID, MsgID: msgID})
	if err != nil {
		return err
	}
	return s.Set(s.ctx, "tbot:referral:"+token, string(data), 0).Err()
}

// PollerStorage

func (s *Storage) GetLastUpdate() (int64, error) {
	val, err := s.Get(s.ctx, "tbot:last-update").Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return 0, nil
		}
		return 0, err
	}
	id, _ := strconv.ParseInt(val, 10, 64)
	return id, nil
}

func (s *Storage) PutLastUpdate(id int64) error {
	val := strconv.FormatInt(id, 10)
	return s.Set(s.ctx, "tbot:last-update", val, 0).Err()
}

// QueueStorage

func (s *Storage) GetChats() (ids []int64, err error) {
	vals, err := s.SMembers(s.ctx, "tbot:chats").Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}
		return nil, err
	}
	for _, v := range vals {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return
}

func (s *Storage) PeekUpdate(chatID int64) (*tbot.Update, error) {
	sChatID := strconv.FormatInt(chatID, 10)
	val, err := s.LIndex(s.ctx, "tbot:updates:"+sChatID, 0).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}
		return nil, err
	}
	var update tbot.Update
	err = json.Unmarshal(val, &update)
	return &update, err
}

func (s *Storage) PopUpdate(chatID int64) error {
	if err := s.SAdd(s.ctx, "tbot:chats", chatID).Err(); err != nil {
		return err
	}

	sChatID := strconv.FormatInt(chatID, 10)
	if err := s.LPop(s.ctx, "tbot:updates:"+sChatID).Err(); err != nil {
		if errors.Is(err, redis.Nil) {
			return nil
		}
		return err
	}
	return nil
}

func (s *Storage) PushUpdate(chatID int64, u *tbot.Update) error {
	data, err := json.Marshal(u)
	if err != nil {
		return err
	}
	sChatID := strconv.FormatInt(chatID, 10)
	return s.RPush(s.ctx, "tbot:updates:"+sChatID, data).Err()
}

// RuntimeStorage

func (s *Storage) GetCursor(chatID int64) (*tbot.Cursor, error) {
	sChatID := strconv.FormatInt(chatID, 10)
	val, err := s.Get(s.ctx, "tbot:cursors:"+sChatID).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}
		return nil, err
	}
	var cursor tbot.Cursor
	err = json.Unmarshal(val, &cursor)
	return &cursor, err
}

func (s *Storage) DelCursor(chatID int64) error {
	event := &repo.ChatEvent{
		ChatID: chatID,
		Type:   repo.ChatEventClosed,
	}
	if err := s.db.ChatEventCreate(s.ctx, event); err != nil {
		return err
	}

	sChatID := strconv.FormatInt(chatID, 10)
	if err := s.Del(s.ctx, "tbot:cursors:"+sChatID).Err(); err != nil {
		return err
	}
	return s.SRem(s.ctx, "tbot:chats", chatID).Err()
}

func (s *Storage) PutCursor(cursor *tbot.Cursor) error {
	data, err := json.Marshal(cursor)
	if err != nil {
		return err
	}
	sChatID := strconv.FormatInt(cursor.ChatID, 10)
	return s.Set(s.ctx, "tbot:cursors:"+sChatID, data, 0).Err()
}

func (s *Storage) GetString(chatID int64, key string) (string, error) {
	key = "tbot:strings:" + strconv.FormatInt(chatID, 10) + ":" + key
	val, err := s.Get(s.ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	return val, nil
}

func (s *Storage) PutString(chatID int64, key, val string) error {
	key = "tbot:strings:" + strconv.FormatInt(chatID, 10) + ":" + key
	return s.Set(s.ctx, key, val, 0).Err()
}

func (s *Storage) DelString(chatID int64, key string) error {
	key = "tbot:strings:" + strconv.FormatInt(chatID, 10) + ":" + key
	return s.Del(s.ctx, key).Err()
}
