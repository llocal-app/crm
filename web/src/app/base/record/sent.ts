import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';

/** Posts a body whose way up is told as it goes, which fetch says nothing of. */
export function sent<T>(url: string, body: Blob | FormData, tell: (part: number) => void): Promise<T> {
  return new Promise((done, failed) => {
    const r = new XMLHttpRequest();
    const fails = () => failed(new HttpErrorResponse({ status: r.status, error: r.responseText, url, headers: new HttpHeaders(r.getAllResponseHeaders()) }));
    r.open('POST', url);
    r.upload.onprogress = e => tell(e.loaded / e.total);
    r.onload = () => (r.status < 300 ? done(JSON.parse(r.responseText)) : fails());
    r.onerror = fails;
    r.send(body);
  });
}
