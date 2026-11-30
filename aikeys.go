package main

import (
	"encoding/json"
	"sync"

	"github.com/egoist/mygo"
)

// The keys of those asked for text are one secret of the system, as the
// sign-ins are: by vendor, read the first time one is wanted.
const aiSecret = "ai-keys"

var aiKeys struct {
	sync.Mutex
	read bool
	of   map[string]string
}

// aiKey returns the key kept for a vendor, "" for none.
func aiKey(vendor string) string {
	aiKeys.Lock()
	defer aiKeys.Unlock()
	if !aiKeys.read {
		aiKeys.read, aiKeys.of = true, map[string]string{}
		if data, err := mygo.Secrets.Get(aiSecret); err == nil {
			json.Unmarshal(data, &aiKeys.of)
		}
	}
	return aiKeys.of[vendor]
}

// saveAIKey keeps the key of a vendor, or forgets it when given "".
func saveAIKey(vendor, key string) error {
	aiKey(vendor) // read first
	aiKeys.Lock()
	defer aiKeys.Unlock()
	if key == "" {
		delete(aiKeys.of, vendor)
	} else {
		aiKeys.of[vendor] = key
	}
	if len(aiKeys.of) == 0 {
		return mygo.Secrets.Delete(aiSecret)
	}
	data, err := json.Marshal(aiKeys.of)
	if err != nil {
		return err
	}
	return mygo.Secrets.Set(aiSecret, data)
}
