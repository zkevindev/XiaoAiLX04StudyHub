// Package webdav reads and writes files on a configured WebDAV server.
package webdav

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var httpClient = &http.Client{
	Transport: &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		IdleConnTimeout:       60 * time.Second,
		DisableCompression:    true,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type Client struct {
	base     url.URL
	username string
	password string
}

type Entry struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Directory bool   `json:"directory"`
	Size      int64  `json:"size"`
}

func New(rawURL, username, password string) (*Client, error) {
	base, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Hostname() == "" ||
		base.User != nil || base.Opaque != "" || base.ForceQuery || base.RawQuery != "" || base.Fragment != "" ||
		hasEscapedSeparator(base.EscapedPath()) || !ValidPath(strings.Trim(base.Path, "/")) {
		return nil, errors.New("请填写有效的 HTTP 或 HTTPS WebDAV 地址，账号和密码请单独填写")
	}
	if strings.Contains(username, ":") || strings.ContainsAny(username+password, "\r\n") {
		return nil, errors.New("WebDAV 用户名或密码格式不正确")
	}
	base.Path = "/" + strings.Trim(base.Path, "/")
	base.RawPath = ""
	return &Client{base: *base, username: username, password: password}, nil
}

func (c *Client) BaseURL() string { return c.base.String() }

// ValidPath accepts decoded paths relative to a configured directory.
func ValidPath(value string) bool {
	if len(value) > 2048 || strings.Contains(value, "\\") || strings.ContainsFunc(value, unicode.IsControl) {
		return false
	}
	if value == "" {
		return true
	}
	for _, part := range strings.Split(value, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func hasEscapedSeparator(value string) bool {
	value = strings.ToLower(value)
	return strings.Contains(value, "%2f") || strings.Contains(value, "%5c")
}

func (c *Client) resource(name string, directory bool) url.URL {
	u := c.base
	if name != "" {
		u.Path = strings.TrimSuffix(u.Path, "/") + "/" + name
	}
	if directory && !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	return u
}

func (c *Client) request(ctx context.Context, method string, target url.URL, body io.Reader, size int64, headers http.Header) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, target.String(), body)
	if err != nil {
		return nil, errors.New("无法构建 WebDAV 请求")
	}
	for key, values := range headers {
		req.Header[key] = values
	}
	if c.username != "" {
		req.SetBasicAuth(c.username, c.password)
	}
	if size >= 0 {
		req.ContentLength = size
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, errors.New("无法连接 WebDAV，请检查服务器网络、地址或证书")
	}
	return resp, nil
}

type statusError int

func (e statusError) Error() string {
	switch int(e) {
	case http.StatusUnauthorized:
		return "WebDAV 用户名或密码错误（401）"
	case http.StatusForbidden:
		return "WebDAV 账号没有所需权限（403）"
	case http.StatusNotFound:
		return "WebDAV 文件或目录不存在（404）"
	case http.StatusMovedPermanently, http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return "WebDAV 地址发生跳转，请填写最终访问地址"
	default:
		return fmt.Sprintf("WebDAV 返回 HTTP %d", e)
	}
}

func Status(err error) int {
	var status statusError
	if errors.As(err, &status) {
		return int(status)
	}
	return 0
}

type multiStatus struct {
	XMLName   xml.Name      `xml:"DAV: multistatus"`
	Responses []davResponse `xml:"DAV: response"`
}

type davResponse struct {
	Href  string `xml:"DAV: href"`
	Stats []struct {
		Status string `xml:"DAV: status"`
		Prop   struct {
			Kind *struct {
				Collection *struct{} `xml:"DAV: collection"`
			} `xml:"DAV: resourcetype"`
			Size string `xml:"DAV: getcontentlength"`
		} `xml:"DAV: prop"`
	} `xml:"DAV: propstat"`
}

func (r davResponse) entry() (entry Entry, found bool) {
	for _, stat := range r.Stats {
		fields := strings.Fields(stat.Status)
		if len(fields) < 2 || fields[1] != "200" {
			continue
		}
		if stat.Prop.Kind != nil {
			found = true
			entry.Directory = stat.Prop.Kind.Collection != nil
		}
		if size, err := strconv.ParseInt(strings.TrimSpace(stat.Prop.Size), 10, 64); err == nil && size > 0 {
			entry.Size = size
		}
	}
	return entry, found
}

func (c *Client) List(ctx context.Context, directory string, depth int) ([]Entry, error) {
	if !ValidPath(directory) {
		return nil, errors.New("WebDAV 目录路径不正确")
	}
	target := c.resource(directory, true)
	const props = `<propfind xmlns="DAV:"><prop><resourcetype/><getcontentlength/></prop></propfind>`
	headers := http.Header{"Depth": {strconv.Itoa(depth)}, "Content-Type": {"application/xml; charset=utf-8"}}
	resp, err := c.request(ctx, "PROPFIND", target, strings.NewReader(props), int64(len(props)), headers)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMultiStatus {
		return nil, statusError(resp.StatusCode)
	}
	const maxListingSize = 4 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxListingSize+1))
	if err != nil || len(data) > maxListingSize {
		return nil, errors.New("无法读取 WebDAV 目录，或目录内容过多")
	}
	var result multiStatus
	if err := xml.Unmarshal(data, &result); err != nil {
		return nil, errors.New("WebDAV 返回了无效的目录列表")
	}
	entries := make([]Entry, 0)
	seen := make(map[string]bool)
	foundDirectory := false
	for _, item := range result.Responses {
		href, err := url.Parse(strings.TrimSpace(item.Href))
		if err != nil || href.Path == "" || href.User != nil || href.Opaque != "" || href.ForceQuery ||
			href.RawQuery != "" || href.Fragment != "" || hasEscapedSeparator(href.EscapedPath()) ||
			!ValidPath(strings.Trim(href.Path, "/")) {
			continue
		}
		u := target.ResolveReference(href)
		if u.Scheme != target.Scheme || !strings.EqualFold(u.Host, target.Host) {
			continue
		}
		entry, ok := item.entry()
		if !ok {
			continue
		}
		fullPath := strings.TrimSuffix(u.Path, "/")
		if fullPath == strings.TrimSuffix(target.Path, "/") {
			foundDirectory = entry.Directory
			continue
		}
		name, inside := strings.CutPrefix(fullPath, target.Path)
		if !inside || name == "" || strings.Contains(name, "/") || seen[name] {
			continue
		}
		seen[name] = true
		entry.Name = name
		entry.Path = path.Join(directory, name)
		entries = append(entries, entry)
	}
	if !foundDirectory {
		return nil, errors.New("WebDAV 未返回可访问的目录，请检查目录路径和权限")
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Directory != entries[j].Directory {
			return entries[i].Directory
		}
		return entries[i].Name < entries[j].Name
	})
	return entries, nil
}

func (c *Client) Open(ctx context.Context, method, name, byteRange string) (*http.Response, error) {
	if !ValidPath(name) || name == "" {
		return nil, errors.New("WebDAV 文件路径不正确")
	}
	headers := make(http.Header)
	if byteRange != "" {
		headers.Set("Range", byteRange)
	}
	resp, err := c.request(ctx, method, c.resource(name, false), nil, 0, headers)
	if err != nil {
		return nil, err
	}
	switch resp.StatusCode {
	case http.StatusOK, http.StatusPartialContent, http.StatusRequestedRangeNotSatisfiable:
		return resp, nil
	default:
		resp.Body.Close()
		return nil, statusError(resp.StatusCode)
	}
}

// UploadBackup publishes a unique archive only after its upload completes.
func (c *Client) UploadBackup(ctx context.Context, name string, archive io.Reader, size int64) error {
	if !ValidPath(name) || name == "" {
		return errors.New("WebDAV 备份路径不正确")
	}
	pending := c.resource(name+".upload", false)
	final := c.resource(name, false)
	removePending := true
	defer func() {
		if removePending {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			if resp, err := c.request(cleanup, http.MethodDelete, pending, nil, 0, nil); err == nil {
				resp.Body.Close()
			}
		}
	}()
	if err := c.write(ctx, http.MethodPut, pending, archive, size, http.Header{
		"Content-Type": {"application/zip"}, "If-None-Match": {"*"},
	}); err != nil {
		removePending = Status(err) != http.StatusPreconditionFailed
		return fmt.Errorf("上传备份失败：%w", err)
	}
	if err := c.write(ctx, "MOVE", pending, nil, 0, http.Header{
		"Destination": {final.String()}, "Overwrite": {"F"},
	}); err != nil {
		return fmt.Errorf("发布备份失败：%w", err)
	}
	removePending = false
	return nil
}

func (c *Client) write(ctx context.Context, method string, target url.URL, body io.Reader, size int64, headers http.Header) error {
	resp, err := c.request(ctx, method, target, body, size, headers)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusNoContent:
		return nil
	default:
		return statusError(resp.StatusCode)
	}
}
