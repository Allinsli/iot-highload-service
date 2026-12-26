package main

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/redis/go-redis/v9"
)

type Store struct {
	db *redis.Client
}

var appendScript = redis.NewScript(`
local rev = redis.call('INCR', KEYS[2])
local previous = redis.call('LRANGE', KEYS[1], 0, 49)
redis.call('LPUSH', KEYS[1], ARGV[1])
redis.call('LTRIM', KEYS[1], 0, 50)
redis.call('EXPIRE', KEYS[1], 3600)
redis.call('EXPIRE', KEYS[2], 3600)
return {rev, previous}
`)

var cacheScript = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
    redis.call('SET', KEYS[2], ARGV[2], 'EX', 60)
end
return 1
`)

var readCacheScript = redis.NewScript(`
local rev = redis.call('GET', KEYS[1])
local raw = redis.call('GET', KEYS[2])
if raw and rev and tostring(cjson.decode(raw).revision) == rev then
    return raw
end
return false
`)

var snapshotScript = redis.NewScript(`
local rev = redis.call('GET', KEYS[2])
local rows = redis.call('LRANGE', KEYS[1], 0, 50)
return {rev or '0', rows}
`)

func keys(device string) (string, string, string) {
	return "hist:" + device,
		"seq:" + device,
		"cache:" + device
}

func decodeHistory(raw []interface{}) ([]Metric, error) {
	history := make([]Metric, 0, len(raw))

	for _, value := range raw {
		str, ok := value.(string)

		if !ok {
			return nil, errors.New("invalid history")
		}

		var metric Metric

		if err := json.Unmarshal([]byte(str), &metric); err != nil {
			return nil, err
		}

		history = append(history, metric)
	}

	return history, nil
}

func (s *Store) Append(ctx context.Context, m Metric) (Analysis, error) {
	h, seq, c := keys(m.Device)

	data, err := json.Marshal(m)
	if err != nil {
		return Analysis{}, err
	}

	raw, err := appendScript.Run(
		ctx, s.db, []string{h, seq}, string(data),
	).Slice()

	if err != nil {
		return Analysis{}, err
	}

	rev := raw[0].(int64)

	history, err := decodeHistory(raw[1].([]interface{}))
	if err != nil {
		return Analysis{}, err
	}

	result := analyze(m, history, rev)

	encoded, err := json.Marshal(result)
	if err != nil {
		return Analysis{}, err
	}

	err = cacheScript.Run(
		ctx, s.db, []string{seq, c}, rev, string(encoded),
	).Err()

	return result, err
}

func (s *Store) Latest(
	ctx context.Context,
	device string,
	bypass bool,
) (Analysis, bool, error) {

	h, seq, c := keys(device)

	if !bypass {
		raw, err := readCacheScript.Run(
			ctx, s.db, []string{seq, c},
		).Text()

		if err == nil {
			var result Analysis

			if json.Unmarshal([]byte(raw), &result) == nil {
				return result, true, nil
			}
		} else if err != redis.Nil {
			return Analysis{}, false, err
		}
	}

	raw, err := snapshotScript.Run(
		ctx, s.db, []string{h, seq},
	).Slice()

	if err != nil {
		return Analysis{}, false, err
	}

	history, err := decodeHistory(raw[1].([]interface{}))
	if err != nil {
		return Analysis{}, false, err
	}

	if len(history) == 0 {
		return Analysis{}, false, redis.Nil
	}

	rev, err := strconv.ParseInt(raw[0].(string), 10, 64)
	if err != nil {
		return Analysis{}, false, err
	}

	result := analyze(history[0], history[1:], rev)

	if !bypass {
		encoded, err := json.Marshal(result)
		if err != nil {
			return Analysis{}, false, err
		}

		err = cacheScript.Run(
			ctx, s.db, []string{seq, c},
			rev, string(encoded),
		).Err()

		if err != nil {
			return Analysis{}, false, err
		}
	}

	return result, false, nil
}