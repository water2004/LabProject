package redisstore

import "encoding/json"

func encodeJSON(value any) ([]byte, error) {
	return json.Marshal(value)
}
