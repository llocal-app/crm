// Command mailhost is a mail host on this machine to try an app's mailboxes with, one mailbox with a few messages in it:
//
//	go run github.com/llocal-app/crm/base/cmd/mailhost -user ada.pine@gmail.com -gmail
//
// It prints what to set as <APP>_HOSTS, so that the app reaches it in place of the real one. On its fourth port,
// /arrive?from=&to=&subject=&text= has a message come and /password?is= changes the password.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/mailtest"
)

func main() {
	user := flag.String("user", "ada@pine.example", "the mailbox's address")
	password := flag.String("password", "practice only", "its password")
	gmail := flag.Bool("gmail", false, "answer as Gmail does")
	imap := flag.String("imap", "", "the IMAP server it stands in for")
	smtp := flag.String("smtp", "", "the SMTP server it stands in for")
	port := flag.Int("port", 8810, "the first of its four ports")
	flag.Parse()
	names := []string{"imap.pine.example", "smtp.pine.example"}
	if *gmail {
		names = []string{"imap.gmail.com", "smtp.gmail.com"}
	}
	if *imap != "" && *smtp != "" {
		names = []string{*imap, *smtp}
	}
	h, err := mailtest.New(os.TempDir(), *user, *password, *gmail, *port, *port+1, *port+2)
	if err != nil {
		log.Fatal(err)
	}
	for i, one := range [][2]string{{"Shelves for the shop", "Could you make six oak shelves by March?"}, {"The shop's measurements", "The wall is 2.4 m wide. The plan is attached."}} {
		h.Arrive(fmt.Sprintf("From: Carol Reed <carol@shop.example>\nTo: %s\nSubject: %s\nMessage-ID: <first%d@shop.example>\nMIME-Version: 1.0\nContent-Type: multipart/mixed; boundary=b\n\n--b\nContent-Type: text/plain; charset=utf-8\n\n%s\n--b\nContent-Type: text/plain; name=plan.txt\nContent-Disposition: attachment; filename=plan.txt\n\nWall: 2.4 m\n--b--\n",
			*user, one[0], i, one[1]), time.Now().Add(time.Duration(i-2)*time.Hour))
	}
	var hosts []string
	for at, stand := range h.Stands(names[0], names[1]) {
		hosts = append(hosts, at+"="+stand)
	}
	fmt.Println(strings.Join(hosts, ","))
	http.HandleFunc("/arrive", func(_ http.ResponseWriter, r *http.Request) {
		h.Arrive(fmt.Sprintf("From: %s\nTo: %s\nSubject: %s\nMessage-ID: <%d@arrives.example>\n\n%s\n", r.FormValue("from"), r.FormValue("to"), r.FormValue("subject"), time.Now().UnixNano(), r.FormValue("text")), time.Now())
	})
	http.HandleFunc("/password", func(_ http.ResponseWriter, r *http.Request) { h.Change(r.FormValue("is")) })
	log.Fatal(http.ListenAndServe(fmt.Sprintf("127.0.0.1:%d", *port+3), nil))
}
