package aof

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strconv"

	"github.com/madhav-02/pocketkv/internal/resp"
)

var recordStart = regexp.MustCompile(`\r\n\*\d\r\n\$\d\r\n(SET|DEL|PEXPIREAT|PERSIST)\r\n`)

// Target gets the changes from a log, one by one.
type Target interface {
	Set(key string, val []byte, at int64)
	Del(key string)
	ExpireAt(key string, at int64)
	Persist(key string)
}

// Load reads the whole log and returns how many changes were in it. No file
// is fine, thats just the first start.
//
// A crash in the middle of a write leaves half a record at the end. That one
// is removed from the file, or new writes would get glued to it. cut is how
// many bytes it had. Anything else that looks wrong is an error and the file
// is not touched.
func Load(path string, to Target) (n int, cut int64, err error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()

	// a record can be a bit longer than the command it came from, EX 5
	// turns into PXAT and a long number
	r := resp.NewReaderLimit(bufio.NewReaderSize(f, 1<<20), resp.MaxCommand+100)
	for ; ; n++ {
		end := r.Pos()
		args, err := r.ReadCommand()
		if err == io.EOF {
			return n, 0, nil
		}
		if err == io.ErrUnexpectedEOF {
			if cut, err = cutTail(f, end); err == nil {
				return n, cut, nil
			}
		}
		if err == nil {
			err = apply(to, args)
		}
		if err != nil {
			return n, 0, fmt.Errorf("%s: record %d: %w", path, n+1, err)
		}
	}
}

// cutTail removes everything after end. If there are more records in there
// its not a half write. Some length is damaged and we would lose good data.
func cutTail(f *os.File, end int64) (int64, error) {
	if _, err := f.Seek(end, io.SeekStart); err != nil {
		return 0, err
	}
	tail, err := io.ReadAll(f)
	if err != nil {
		return 0, err
	}
	if recordStart.Match(tail) {
		return 0, errors.New("damaged, there are more records after it")
	}
	if err := f.Truncate(end); err != nil {
		return 0, err
	}
	return int64(len(tail)), f.Sync()
}

// apply only knows the records that Log writes, not every command.
func apply(to Target, args [][]byte) error {
	if len(args) < 2 {
		return errors.New("too short")
	}
	name, key := string(args[0]), string(args[1])

	switch {
	case name == "SET" && len(args) == 3:
		to.Set(key, args[2], 0)
	case name == "SET" && len(args) == 5 && string(args[3]) == "PXAT":
		at, err := parseTime(args[4])
		if err != nil {
			return err
		}
		to.Set(key, args[2], at)
	case name == "DEL" && len(args) == 2:
		to.Del(key)
	case name == "PEXPIREAT" && len(args) == 3:
		at, err := parseTime(args[2])
		if err != nil {
			return err
		}
		to.ExpireAt(key, at)
	case name == "PERSIST" && len(args) == 2:
		to.Persist(key)
	default:
		return fmt.Errorf("dont know %.20q with %d arguments", name, len(args)-1)
	}
	return nil
}

func parseTime(b []byte) (int64, error) {
	at, err := strconv.ParseInt(string(b), 10, 64)
	if err != nil || at <= 0 {
		return 0, fmt.Errorf("bad expiry time %.20q", b)
	}
	return at, nil
}
