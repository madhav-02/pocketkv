package aof

import (
	"errors"
	"os"
)

func lock(*os.File) error {
	return errors.New("saving to a log is not supported on windows")
}
