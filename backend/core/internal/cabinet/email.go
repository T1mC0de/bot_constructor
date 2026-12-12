package cabinet

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"fmt"
	"html/template"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strings"
	"time"
)

//go:embed email.html
var emailHTML string

//go:embed email-logo.png
var emailLogo []byte

var confirmationTemplate = template.Must(template.New("confirmation").Parse(emailHTML))

// confirmationEmail is self-contained: plain text, HTML and a CID logo, with no remote assets.
func confirmationEmail(from, to, code, name string) ([]byte, error) {
	sender, err := mail.ParseAddress(from)
	if err != nil {
		return nil, err
	}
	recipient, err := mail.ParseAddress(to)
	if err != nil {
		return nil, err
	}
	sender.Name = "Ботконструктор"
	greeting := "Здравствуйте!"
	if strings.TrimSpace(name) != "" {
		greeting = "Здравствуйте, " + strings.TrimSpace(name) + "!"
	}
	var html bytes.Buffer
	if err = confirmationTemplate.Execute(&html, struct{ Greeting, Code string }{greeting, code}); err != nil {
		return nil, err
	}
	plain := fmt.Sprintf("%s\n\nВаш код подтверждения: %s\n\nВведите его на сайте Ботконструктора. Код действует 10 минут и подходит только для одного входа. Никому его не сообщайте.\n\nЕсли вы не запрашивали код, просто проигнорируйте это письмо.\n", greeting, code)
	var alternatives bytes.Buffer
	alternative := multipart.NewWriter(&alternatives)
	for _, part := range []struct{ kind, content string }{{"text/plain", plain}, {"text/html", html.String()}} {
		writer, err := alternative.CreatePart(textproto.MIMEHeader{"Content-Type": {part.kind + "; charset=utf-8"}, "Content-Transfer-Encoding": {"quoted-printable"}})
		if err != nil {
			return nil, err
		}
		encoded := quotedprintable.NewWriter(writer)
		if _, err = encoded.Write([]byte(part.content)); err != nil {
			return nil, err
		}
		if err = encoded.Close(); err != nil {
			return nil, err
		}
	}
	if err = alternative.Close(); err != nil {
		return nil, err
	}
	var result bytes.Buffer
	related := multipart.NewWriter(&result)
	fmt.Fprintf(&result, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/related; boundary=%q\r\n\r\n", sender.String(), recipient.String(), mime.QEncoding.Encode("utf-8", "Код подтверждения — Ботконструктор"), time.Now().Format(time.RFC1123Z), related.Boundary())
	writer, err := related.CreatePart(textproto.MIMEHeader{"Content-Type": {fmt.Sprintf("multipart/alternative; boundary=%q", alternative.Boundary())}})
	if err != nil {
		return nil, err
	}
	if _, err = writer.Write(alternatives.Bytes()); err != nil {
		return nil, err
	}
	writer, err = related.CreatePart(textproto.MIMEHeader{"Content-Type": {"image/png"}, "Content-Transfer-Encoding": {"base64"}, "Content-ID": {"<logo@botconstructor>"}, "Content-Disposition": {"inline; filename=logo.png"}})
	if err != nil {
		return nil, err
	}
	encoded := base64.StdEncoding.EncodeToString(emailLogo)
	for len(encoded) > 0 {
		n := 76
		if len(encoded) < n {
			n = len(encoded)
		}
		if _, err = fmt.Fprint(writer, encoded[:n]+"\r\n"); err != nil {
			return nil, err
		}
		encoded = encoded[n:]
	}
	if err = related.Close(); err != nil {
		return nil, err
	}
	return result.Bytes(), nil
}
