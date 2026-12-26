package protocol

import "errors"

const TargetExistsCode = "target_exists"

type FileError struct {
	Message string `json:"error"`
	Code    string `json:"error_code,omitempty"`
}

func (e *FileError) Error() string { return e.Message }
func TargetExists(name string) *FileError {
	return &FileError{Message: "目标已存在: " + name, Code: TargetExistsCode}
}
func FileErrorResponse(err error) *FileError {
	var fe *FileError
	if errors.As(err, &fe) {
		return fe
	}
	return &FileError{Message: err.Error()}
}
