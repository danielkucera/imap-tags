package backend

import (
	"bufio"
	"bytes"
	"io"
	"io/ioutil"
	"net/mail"
	"path/filepath"
	//"regexp"
	"strings"
	"time"
	"os"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/backend/backendutil"
	"github.com/emersion/go-message"
	"github.com/emersion/go-message/textproto"
)

type Message struct {
	Uid     uint32
	Date    time.Time
	Size    uint32
	Flags   []string
	Headers []byte
	Content []byte
	Path    string
}

func GetMessage(id uint32) (*Message, error) {
	var flags string
	msg := &Message{Uid: id}
	err := db.QueryRow("SELECT date,size,flags,headers,path FROM messages WHERE id = ?", id).Scan(&msg.Date, &msg.Size, &flags, &msg.Headers, &msg.Path)
	if err != nil {
		DoLog(err.Error())
		return nil, err
	}

	if len(flags) > 0 {
		msg.Flags = strings.Split(flags, ",")
	}

	return msg, nil
}

func (m *Message) GetPath() (string, error) {
	dir := "/home/danman/Maildir/cur/"
	filename := strings.Split(m.Path, ":")[0]
	pattern := filename + "*"

	fullname := dir + filename
	if _, err := os.Stat(fullname); err == nil {
		return fullname, nil
	}

	d, err := os.Open(dir)
	if err != nil {
		return "", err
	}
	defer d.Close()

	names, _ := d.Readdirnames(-1)

	for _, n := range names {
		matched, err := filepath.Match(pattern, n)
		if err != nil {
			return "", err
		}
		if matched {
			fullpath := dir + n
			DoLog("found path: %s", fullpath)
			return fullpath, nil
		}
	}

	return "", nil
}

func (m *Message) Body() []byte {

	if len(m.Content) > 0 {
		return m.Content
	}

	path, err := m.GetPath()
	if err != nil {
		return nil
	}

	body, err := ioutil.ReadFile(path)

	if err != nil {
		DoLog("body read err: %s", err.Error())
		return nil
	}

	//re := regexp.MustCompile(`([^\r]?)\n`)
	//m.Content = re.ReplaceAll(body, []byte("$1\r\n"))
	m.Content = body

	if len(os.Getenv("DEBUG_CONTENT")) > 0 {
		DoLog(string(m.Content))
	}

	DoLog("body path: %s, len: %d, replace len: %d", path, len(body), len(m.Content))

	return m.Content
}

func (m *Message) entity() (*message.Entity, error) {
	body := bytes.NewReader(m.Body())
	return message.Read(body)
}

func (m *Message) headerAndBody() (textproto.Header, io.Reader, error) {
	bodyr := bytes.NewReader(m.Body())
	body := bufio.NewReader(bodyr)
	hdr, err := textproto.ReadHeader(body)
	return hdr, body, err
}

func (m *Message) Parse() (*mail.Message, error) {
	r := bytes.NewReader(m.Body())
	return mail.ReadMessage(r)
}

func (m *Message) Fetch(seqNum uint32, items []imap.FetchItem) (*imap.Message, error) {
	DoLog("fetch seq %d", seqNum)
	fetched := imap.NewMessage(seqNum, items)
	for _, item := range items {
		switch item {
		case imap.FetchEnvelope:
			hdr, _, _ := m.headerAndBody()
			fetched.Envelope, _ = backendutil.FetchEnvelope(hdr)
		case imap.FetchBody, imap.FetchBodyStructure: {
			hdr, body, _ := m.headerAndBody()
			bs, err := backendutil.FetchBodyStructure(hdr, body, item == imap.FetchBodyStructure)
			if err != nil || bs == nil {
				DoLog("fetchbodystructure err: %e, hdr: %s, body: %s", err, hdr, body)
			} else {
				fetched.BodyStructure = bs
				//fetched.BodyStructure.Size = 1 //workaround until size parser implementation
			}
			DoLog("bodystruct %+v - err: %s", fetched.BodyStructure, err)
		}
		case imap.FetchFlags:
			fetched.Flags = m.Flags
		case imap.FetchInternalDate:
			fetched.InternalDate = m.Date
		case imap.FetchRFC822Size:
			fetched.Size = m.Size
		case imap.FetchUid:
			fetched.Uid = m.Uid
		default:
			section, err := imap.ParseBodySectionName(item)
			if err != nil {
				break
			}

			body := bufio.NewReader(bytes.NewReader(m.Body()))
			hdr, err := textproto.ReadHeader(body)
			if err != nil {
				return nil, err
			}

			l, _ := backendutil.FetchBodySection(hdr, body, section)
			fetched.Body[section] = l
		}
	}

	DoLog("fetched seq %d", seqNum)
	return fetched, nil
}

func (m *Message) Match(seqNum uint32, c *imap.SearchCriteria) (bool, error) {
	e, _ := m.entity()
	return backendutil.Match(e, seqNum, m.Uid, m.Date, m.Flags, c)
}
