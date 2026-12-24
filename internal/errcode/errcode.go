// Package errcode identifies the player's next action without matching diagnostic text.
package errcode

import "errors"

type Code string

const (
	// Unknown tells the page to show the server's diagnostic text.
	Unknown Code = "unknown"
	// SettingsChanged asks the page to reload settings and reapply the player's change.
	SettingsChanged       Code = "settings_changed"
	MissingDownloads      Code = "missing_downloads"
	LicenseRequired       Code = "license_required"
	InstancePending       Code = "instance_pending"
	InstanceNotStopped    Code = "instance_not_stopped"
	MicrophoneUnavailable Code = "microphone_unavailable"
	ApplicationNotRunning Code = "application_not_running"
	ApplicationEnded      Code = "application_ended"
	MultipleApplications  Code = "multiple_applications"
	ChatboxSend           Code = "chatbox_send"
	Template              Code = "template"
	TranslatorExited      Code = "translator_exited"
	DownloadHTTP          Code = "download_http"
	DownloadIntegrity     Code = "download_integrity"
	DiskWrite             Code = "disk_write"
	GlossaryLimit         Code = "glossary_limit"
	GlossaryLanguage      Code = "glossary_language"
	GlossarySameLanguage  Code = "glossary_same_language"
	GlossaryRequired      Code = "glossary_required"
	GlossaryControl       Code = "glossary_control"
	GlossaryLength        Code = "glossary_length"
	GlossaryReading       Code = "glossary_reading"
)

// Location uses a zero-based index in the validated list and the field's settings JSON name.
type Location struct {
	Index int    `json:"index"`
	Field string `json:"field"`
}

type coded struct {
	code     Code
	err      error
	location *Location
}

func (e *coded) Error() string { return e.err.Error() }
func (e *coded) Unwrap() error { return e.err }

func With(code Code, err error) error {
	if err == nil {
		return nil
	}
	return &coded{code: code, err: err}
}

func At(code Code, index int, field string, err error) error {
	if err == nil {
		return nil
	}
	return &coded{code: code, err: err, location: &Location{Index: index, Field: field}}
}

func LocationOf(err error) *Location {
	var e *coded
	if errors.As(err, &e) {
		return e.location
	}
	return nil
}

func Of(err error) Code {
	if err == nil {
		return ""
	}
	var e *coded
	if errors.As(err, &e) {
		return e.code
	}
	return Unknown
}
