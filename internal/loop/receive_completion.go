package loop

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ReceiveSet identifies immutable deliveries in one recipient's mailbox.
type ReceiveSet struct {
	Count  int    `json:"count"`
	Digest string `json:"digest"`
}

// ReceiveSetOf takes ownership of names and sorts it into canonical byte order.
func ReceiveSetOf(names []string) ReceiveSet {
	sort.Strings(names)
	hash := sha256.New()
	var size [4]byte
	count := 0
	for i, name := range names {
		if i > 0 && names[i-1] == name {
			continue
		}
		binary.BigEndian.PutUint32(size[:], uint32(len(name)))
		hash.Write(size[:])
		hash.Write([]byte(name))
		count++
	}
	return ReceiveSet{Count: count, Digest: hex.EncodeToString(hash.Sum(nil))}
}

func HeldSet(messages []Message) ReceiveSet {
	names := make([]string, len(messages))
	for i, msg := range messages {
		names[i] = msg.Filename
	}
	return ReceiveSetOf(names)
}

func ValidReceiveDigest(s string) bool {
	if len(s) != 2*sha256.Size || s != strings.ToLower(s) {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

type receiveCompletion struct {
	Session string `json:"session"`
	ReceiveSet
}

func receiveCompletionPath(cfg *Config, id string) string {
	return filepath.Join(cfg.AgentStateDir(id), "receive-completion.json")
}

// InvalidateReceiveCompletion makes the previous output ineligible before claiming.
func InvalidateReceiveCompletion(cfg *Config, id string) error {
	path := receiveCompletionPath(cfg, id)
	if err := os.Remove(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return syncDir(filepath.Dir(path))
}

func SaveReceiveCompletion(cfg *Config, id, session string, set ReceiveSet) error {
	data, err := json.Marshal(receiveCompletion{Session: session, ReceiveSet: set})
	if err != nil {
		return err
	}
	return atomicWriteFile(receiveCompletionPath(cfg, id), data)
}

func ReadReceiveCompletion(cfg *Config, id, session string) (ReceiveSet, error) {
	data, err := ReadFileLimit(receiveCompletionPath(cfg, id), MaxGuardLatchBytes)
	if err != nil {
		return ReceiveSet{}, err
	}
	record := receiveCompletion{ReceiveSet: ReceiveSet{Count: -1}}
	if err := json.Unmarshal(data, &record); err != nil {
		return ReceiveSet{}, err
	}
	if session == "" || record.Session != session || record.Count < 0 || !ValidReceiveDigest(record.Digest) {
		return ReceiveSet{}, fmt.Errorf("invalid receive/output completion for this session")
	}
	return record.ReceiveSet, nil
}

// HeldCounts returns recognized and malformed counts, or nil for an unreadable directory.
func HeldCounts(cfg *Config, id string) (*int, int) {
	messages, skipped, err := ListClaimedMessagesWithSkipped(cfg.AgentClaimedDir(id))
	if err != nil {
		return nil, 0
	}
	count := len(messages)
	return &count, len(skipped)
}

// CheckHeldReadable inspects the same regular-file and size constraints as
// check without reading every held body to render a status report.
func CheckHeldReadable(path string) error {
	f, err := openRegularNoFollow(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if st.Size() > MaxInboxMessageBytes {
		return &FileTooLargeError{Path: path, Max: MaxInboxMessageBytes}
	}
	return nil
}
