package loop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixtureMessageID(to, from string, n uint64) TsID {
	return TsID{To: to, From: from, Stamp: "20260730T182415123456Z", Suffix: fmt.Sprintf("%032x", n)}
}

func writeTestInbox(t *testing.T, inbox, from string, seq uint64, content []byte) Message {
	t.Helper()
	id := fixtureMessageID("", from, seq)
	path := filepath.Join(inbox, id.Filename())
	mustWrite(t, path, content)
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	return Message{
		Path:     path,
		Filename: id.Filename(),
		Sender:   from,
	}
}

func TestWriteListArchiveMessage(t *testing.T) {
	root := t.TempDir()
	inbox := filepath.Join(root, "inbox", "claude-code")
	archive := filepath.Join(root, "archive")

	if err := os.MkdirAll(inbox, 0o755); err != nil {
		t.Fatal(err)
	}
	id := fixtureMessageID("claude-code", "codex", 1)
	if _, err := writeTsMessage(inbox, id, []byte("hello\n")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(inbox, id.Filename())
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("message mode = %o, want 600", got)
	}

	msgs, err := ListInboxMessages(inbox)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0].Filename != id.Filename() {
		t.Fatalf("messages = %#v, want one %s", msgs, id.Filename())
	}

	consumed := time.Date(2026, 5, 9, 16, 33, 0, 0, time.UTC)
	if _, err := ArchiveMessage(msgs[0], archive, "claude-code", consumed); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("source still exists or unexpected stat error: %v", err)
	}

	entries, err := os.ReadDir(archive)
	if err != nil {
		t.Fatal(err)
	}
	archiveInfo, err := os.Stat(archive)
	if err != nil {
		t.Fatal(err)
	}
	if got := archiveInfo.Mode().Perm(); got != 0o700 {
		t.Fatalf("archive dir mode = %o, want 700", got)
	}
	if len(entries) != 1 {
		t.Fatalf("archive entries = %d, want 1", len(entries))
	}
	want := "2026-05-09T16-33-00Z_to-claude-code_" + id.Filename()
	if entries[0].Name() != want {
		t.Fatalf("archive filename = %q, want %q", entries[0].Name(), want)
	}
}

func TestArchiveMessageRejectsExistingDestination(t *testing.T) {
	root := t.TempDir()
	inbox := filepath.Join(root, "inbox", "claude-code")
	archive := filepath.Join(root, "archive")
	consumed := time.Date(2026, 5, 9, 16, 33, 0, 0, time.UTC)

	if err := os.MkdirAll(inbox, 0o755); err != nil {
		t.Fatal(err)
	}
	msg := writeTestInbox(t, inbox, "codex", 1, []byte("hello\n"))

	dest := filepath.Join(archive, "2026-05-09T16-33-00Z_to-claude-code_"+msg.Filename)
	if err := os.MkdirAll(archive, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, []byte("existing\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := ArchiveMessage(msg, archive, "claude-code", consumed); err == nil {
		t.Fatal("expected archive collision error")
	}
	if got, err := os.ReadFile(dest); err != nil || string(got) != "existing\n" {
		t.Fatalf("archive destination overwritten: got %q err %v", got, err)
	}
	if _, err := os.Stat(msg.Path); err != nil {
		t.Fatalf("source removed after failed archive: %v", err)
	}
}

func TestArchiveMessageIdempotentWhenSourceAlreadyArchived(t *testing.T) {
	root := t.TempDir()
	inbox := filepath.Join(root, "inbox", "claude-code")
	archive := filepath.Join(root, "archive")
	consumed := time.Date(2026, 5, 9, 16, 33, 0, 0, time.UTC)

	if err := os.MkdirAll(inbox, 0o755); err != nil {
		t.Fatal(err)
	}
	msg := writeTestInbox(t, inbox, "codex", 1, []byte("hello\n"))

	first, err := ArchiveMessage(msg, archive, "claude-code", consumed)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ArchiveMessage(msg, archive, "claude-code", consumed)
	if err != nil {
		t.Fatalf("re-archiving an already moved message should be idempotent: %v", err)
	}
	if second != first {
		t.Fatalf("second archive path = %q, want %q", second, first)
	}
	if _, err := os.Stat(msg.Path); !os.IsNotExist(err) {
		t.Fatalf("source should remain absent after idempotent archive, stat err=%v", err)
	}
	entries, err := os.ReadDir(archive)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("archive entries = %d, want 1", len(entries))
	}
}

func TestArchiveMessageIdempotentWhenDestinationIsSameFile(t *testing.T) {
	root := t.TempDir()
	inbox := filepath.Join(root, "inbox", "claude-code")
	archive := filepath.Join(root, "archive")
	consumed := time.Date(2026, 5, 9, 16, 33, 0, 0, time.UTC)

	if err := os.MkdirAll(inbox, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(archive, 0o755); err != nil {
		t.Fatal(err)
	}
	msg := writeTestInbox(t, inbox, "codex", 1, []byte("hello\n"))
	dest := ArchiveMessageDest(msg, archive, "claude-code", consumed)
	if err := os.Link(msg.Path, dest); err != nil {
		t.Skipf("hardlink setup unavailable: %v", err)
	}

	got, err := ArchiveMessage(msg, archive, "claude-code", consumed)
	if err != nil {
		t.Fatalf("same-inode archive collision should be idempotent: %v", err)
	}
	if got != dest {
		t.Fatalf("archive path = %q, want %q", got, dest)
	}
	if _, err := os.Stat(msg.Path); !os.IsNotExist(err) {
		t.Fatalf("source should be removed after same-inode idempotent archive, stat err=%v", err)
	}
	if body, err := os.ReadFile(dest); err != nil || string(body) != "hello\n" {
		t.Fatalf("archive body = %q err=%v, want hello", body, err)
	}
}

func TestWriteTsMessageCleansTempFile(t *testing.T) {
	root := t.TempDir()
	inbox := filepath.Join(root, "inbox", "claude-code")
	if err := os.MkdirAll(inbox, 0o755); err != nil {
		t.Fatal(err)
	}

	id := fixtureMessageID("claude-code", "codex", 1)
	if _, err := writeTsMessage(inbox, id, []byte("hello\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(inbox, id.Filename())); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(inbox)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), tempFilePrefix) {
			t.Fatalf("temp file should be cleaned after successful link; found %s", e.Name())
		}
	}
}

// ListInboxMessagesWithSkipped must surface files that look like message
// attempts but fail filename parsing, while keeping
// expected noise (.tmp_*, dotfiles, dirs, symlinks) silent.
func TestListInboxMessagesWithSkippedReportsMalformedNames(t *testing.T) {
	root := t.TempDir()
	inbox := filepath.Join(root, "inbox", "claude-code")
	if err := os.MkdirAll(inbox, 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. Valid message — should appear in msgs.
	writeTestInbox(t, inbox, "codex", 1, []byte("hello\n"))

	// 2. Malformed filename left by a writer.
	mustWrite(t, filepath.Join(inbox, "from-gemini-cli_seq-notdigits.md"),
		[]byte("---\nfrom: gemini-cli\n---\n"))

	// 3. Malformed: no canonical structure at all.
	mustWrite(t, filepath.Join(inbox, "stray-message.md"),
		[]byte("not a agentchute message"))

	// 4. Expected noise (must NOT appear in skipped).
	mustWrite(t, filepath.Join(inbox, ".DS_Store"), []byte{})
	mustWrite(t, filepath.Join(inbox, ".tmp_in-flight"), []byte{})
	if err := os.MkdirAll(filepath.Join(inbox, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}

	msgs, skipped, err := ListInboxMessagesWithSkipped(inbox)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 {
		t.Fatalf("msgs = %d, want 1", len(msgs))
	}
	if len(skipped) != 2 {
		t.Fatalf("skipped = %v, want 2 entries (gemini-cli + stray)", skipped)
	}
	// Sorted lexicographically ('f' < 's').
	want := []string{
		"from-gemini-cli_seq-notdigits.md",
		"stray-message.md",
	}
	for i, name := range want {
		if skipped[i] != name {
			t.Errorf("skipped[%d] = %q, want %q", i, skipped[i], name)
		}
	}
}

func TestInboxPerSenderOrder(t *testing.T) {
	dir := t.TempDir()
	first := fixtureMessageID("", "alice", 1)
	second := fixtureMessageID("", "alice", 2)
	third := fixtureMessageID("", "alice", 1)
	third.Stamp = "20260730T182415123457Z"
	other := fixtureMessageID("", "bob", 1)
	other.Stamp = "20260729T182415123456Z"
	for _, id := range []TsID{other, third, second, first} {
		mustWrite(t, filepath.Join(dir, id.Filename()), []byte("body"))
	}
	messages, err := ListInboxMessages(dir)
	want := []TsID{first, second, third, other}
	if err != nil || len(messages) != len(want) {
		t.Fatalf("listing: %v, %v", messages, err)
	}
	for i, id := range want {
		if messages[i].Filename != id.Filename() {
			t.Errorf("message %d: got %q, want %q", i, messages[i].Filename, id.Filename())
		}
	}
}

func TestListInboxMessagesWithSkippedIgnoresVanishedEntries(t *testing.T) {
	oldReadInboxDir := readInboxDir
	t.Cleanup(func() { readInboxDir = oldReadInboxDir })

	inbox := t.TempDir()
	valid := fixtureMessageID("", "codex", 1).Filename()
	vanished := fixtureMessageID("", "gemini-cli", 2).Filename()
	readInboxDir = func(string) ([]os.DirEntry, error) {
		return []os.DirEntry{
			fakeDirEntry{name: ".tmp_in-flight", infoErr: &os.PathError{Op: "lstat", Path: ".tmp_in-flight", Err: os.ErrNotExist}},
			fakeDirEntry{name: vanished, infoErr: &os.PathError{Op: "lstat", Path: vanished, Err: os.ErrNotExist}},
			fakeDirEntry{name: valid, mode: 0o600},
		}, nil
	}

	msgs, skipped, err := ListInboxMessagesWithSkipped(inbox)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0].Filename != valid {
		t.Fatalf("msgs = %#v, want one surviving message %s", msgs, valid)
	}
	if len(skipped) != 0 {
		t.Fatalf("skipped = %v, want empty; vanished files should be ignored", skipped)
	}
}

func TestListInboxMessagesWithSkippedReturnsNonVanishedInfoError(t *testing.T) {
	oldReadInboxDir := readInboxDir
	t.Cleanup(func() { readInboxDir = oldReadInboxDir })

	infoErr := &os.PathError{Op: "lstat", Path: "blocked", Err: os.ErrPermission}
	readInboxDir = func(string) ([]os.DirEntry, error) {
		return []os.DirEntry{fakeDirEntry{name: "blocked", infoErr: infoErr}}, nil
	}

	_, _, err := ListInboxMessagesWithSkipped(t.TempDir())
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("err = %v, want os.ErrPermission", err)
	}
}

type fakeDirEntry struct {
	name    string
	mode    os.FileMode
	infoErr error
}

func (e fakeDirEntry) Name() string      { return e.name }
func (e fakeDirEntry) IsDir() bool       { return e.mode.IsDir() }
func (e fakeDirEntry) Type() os.FileMode { return e.mode.Type() }
func (e fakeDirEntry) Info() (os.FileInfo, error) {
	if e.infoErr != nil {
		return nil, e.infoErr
	}
	return fakeFileInfo{name: e.name, mode: e.mode}, nil
}

type fakeFileInfo struct {
	name string
	mode os.FileMode
}

func (i fakeFileInfo) Name() string       { return i.name }
func (i fakeFileInfo) Size() int64        { return 0 }
func (i fakeFileInfo) Mode() os.FileMode  { return i.mode }
func (i fakeFileInfo) ModTime() time.Time { return time.Time{} }
func (i fakeFileInfo) IsDir() bool        { return i.mode.IsDir() }
func (i fakeFileInfo) Sys() any           { return nil }

func TestQuarantineInboxFile(t *testing.T) {
	root := t.TempDir()
	inbox := filepath.Join(root, "inbox", "claude-code")
	malformed := filepath.Join(root, "malformed")
	if err := os.MkdirAll(inbox, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(inbox, "garbage_from-gemini-cli.md")
	mustWrite(t, src, []byte("malformed content\n"))

	now := time.Date(2026, 5, 12, 4, 0, 0, 0, time.UTC)
	dest, err := QuarantineInboxFile(src, malformed, "claude-code", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Errorf("source still exists after quarantine: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read quarantined file: %v", err)
	}
	if string(got) != "malformed content\n" {
		t.Errorf("content not preserved through quarantine: %q", got)
	}
	wantSuffix := "_to-claude-code_garbage_from-gemini-cli.md"
	if !strings.HasSuffix(dest, wantSuffix) {
		t.Errorf("quarantined name %q missing expected suffix %q", dest, wantSuffix)
	}

	// Second call with the same source name should not overwrite the first.
	mustWrite(t, src, []byte("second content\n"))
	if _, err := QuarantineInboxFile(src, malformed, "claude-code", now); err == nil {
		t.Fatal("expected collision error on second quarantine with same name + ts; got nil")
	}
}

func TestListInboxMessagesSkipsSymlinks(t *testing.T) {
	root := t.TempDir()
	inbox := filepath.Join(root, "inbox", "claude-code")
	if err := os.MkdirAll(inbox, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "target.md")
	if err := os.WriteFile(target, []byte("not an inbox message\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(inbox, fixtureMessageID("", "codex", 1).Filename())
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	msgs, err := ListInboxMessages(inbox)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 0 {
		t.Fatalf("symlink inbox entry was listed: %#v", msgs)
	}
}

func TestListInboxMessagesTimestampFromFilename(t *testing.T) {
	inbox := t.TempDir()
	id := TsID{
		From:   "alice",
		Stamp:  "20260730T182415123456Z",
		Suffix: testTsSuffix,
	}
	path := filepath.Join(inbox, id.Filename())
	mustWrite(t, path, []byte("timestamp"))
	mtime := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}

	msgs, err := ListInboxMessages(inbox)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 {
		t.Fatalf("msgs = %d, want 1", len(msgs))
	}
	want, _ := ParseStamp(id.Stamp)
	if !msgs[0].Timestamp.Equal(want) {
		t.Fatalf("timestamp message Timestamp = %s, want filename stamp %s (mtime was %s)", msgs[0].Timestamp, want, mtime)
	}
}
