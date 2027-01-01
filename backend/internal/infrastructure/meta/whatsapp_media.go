package meta

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
)

const waMediaMax = 16 * 1024 * 1024

var waMediaSlots = make(chan struct{}, 2)
var waMediaID = regexp.MustCompile(`^[0-9]{5,50}$`)
var waMediaTypes = map[string]string{
	"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp",
	"video/mp4": ".mp4", "video/3gpp": ".3gp", "audio/ogg": ".ogg", "audio/mpeg": ".mp3", "audio/mp4": ".m4a", "audio/aac": ".aac", "audio/amr": ".amr",
	"application/pdf": ".pdf", "application/msword": ".doc", "application/vnd.openxmlformats-officedocument.wordprocessingml.document": ".docx", "application/vnd.ms-excel": ".xls", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": ".xlsx", "text/plain": ".txt",
}

func trustedWhatsAppMediaURL(raw string) bool {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" {
		return false
	}
	return u.Hostname() == "lookaside.fbsbx.com" || u.Hostname() == "lookaside.facebook.com" || u.Hostname() == "graph.facebook.com"
}

func (g *GraphConnector) WhatsAppMedia(ctx context.Context, account, phone, reference string) (domain.WhatsAppMedia, error) {
	var out domain.WhatsAppMedia
	var ref WhatsAppAttachment
	if g.db == nil || account == "" || !waMediaID.MatchString(phone) || json.Unmarshal([]byte(reference), &ref) != nil || !waMediaID.MatchString(ref.ID) {
		return out, errors.New("invalid attachment reference")
	}
	var connection database.MetaWhatsAppConnectionModel
	if err := g.db.WithContext(ctx).Where("account_id=? AND phone_number_id=?", account, phone).Take(&connection).Error; err != nil {
		return out, errors.New("attachment channel unavailable")
	}
	token := g.decryptToken(connection.AccessToken)
	if token == "" {
		return out, errors.New("attachment token unavailable")
	}
	select {
	case waMediaSlots <- struct{}{}:
		defer func() { <-waMediaSlots }()
	case <-ctx.Done():
		return out, ctx.Err()
	}
	// Meta returns a short-lived authenticated URL; never forward it or its
	// credential to the browser or an untrusted redirect.
	client := *g.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	lookup := "https://graph.facebook.com/" + g.cfg.Version + "/" + ref.ID + "?phone_number_id=" + url.QueryEscape(phone)
	fetch := func(raw string) (*http.Response, error) {
		if !trustedWhatsAppMediaURL(raw) {
			return nil, errors.New("untrusted media URL")
		}
		req, e := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
		if e != nil {
			return nil, e
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, e := client.Do(req)
		if e != nil {
			return nil, errors.New("media provider unavailable")
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			return nil, errors.New("media provider rejected request")
		}
		return resp, nil
	}
	response, e := fetch(lookup)
	if e != nil {
		return out, e
	}
	var meta struct {
		ID   string      `json:"id"`
		URL  string      `json:"url"`
		MIME string      `json:"mime_type"`
		Size json.Number `json:"file_size"`
	}
	e = json.NewDecoder(io.LimitReader(response.Body, 65536)).Decode(&meta)
	response.Body.Close()
	mimeType, _, _ := mime.ParseMediaType(meta.MIME)
	ext, ok := waMediaTypes[mimeType]
	if e != nil || meta.ID != ref.ID || !ok || !trustedWhatsAppMediaURL(meta.URL) {
		return out, errors.New("invalid media provider evidence")
	}
	if meta.Size != "" {
		size, e := meta.Size.Int64()
		if e != nil || size <= 0 || size > waMediaMax {
			return out, errors.New("media size unsupported")
		}
	}
	response, e = fetch(meta.URL)
	if e != nil {
		return out, e
	}
	defer response.Body.Close()
	actual, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if actual != mimeType && actual != "application/octet-stream" {
		return out, errors.New("unexpected media type")
	}
	if response.ContentLength > waMediaMax {
		return out, errors.New("media size unsupported")
	}
	data, e := io.ReadAll(io.LimitReader(response.Body, waMediaMax+1))
	if e != nil || len(data) == 0 || len(data) > waMediaMax {
		return out, errors.New("media size unsupported")
	}
	if meta.Size != "" {
		size, _ := meta.Size.Int64()
		if int64(len(data)) != size {
			return out, errors.New("incomplete media")
		}
	}
	filename := strings.TrimSpace(path.Base(strings.ReplaceAll(ref.Filename, "\\", "/")))
	// Use a provider-verified extension, never a script or other unexpected extension.
	if filename == "." || filename == "" || len(filename) > 180 || strings.ContainsAny(filename, "\r\n\x00") || strings.ToLower(path.Ext(filename)) != ext {
		filename = "whatsapp-" + ref.ID + ext
	}
	return domain.WhatsAppMedia{Data: data, ContentType: mimeType, Filename: filename}, nil
}
