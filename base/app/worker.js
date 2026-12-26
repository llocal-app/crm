// What the app's own browser does with no page of it open. `app` is written over this as it is served: the version, and the
// starts of the addresses whose last answers are kept. It keeps nothing unless it is asked for as /worker.js?keeps.
const keeps = new URL(location).searchParams.has('keeps') && 'navigationPreload' in registration;
const shell = `shell ${app.version}`, frame = ['/api/catalog', '/_llocal/me', '/api/records/user'], most = 100;
const path = request => new URL(request.url).pathname, down = got => got.status > 501 && got.status < 505;

addEventListener('install', e => { skipWaiting(); if (keeps) e.waitUntil(take()); });

/** The whole version at once, so that every screen of it opens, and a page of it still does once there is a later one. */
async function take() {
  const [page, files] = await Promise.all(['/', '/worker.files'].map(at => fetch(at)));
  if (!page.ok || !files.ok) throw new Error(`${page.status}, ${files.status}`);
  const cache = await caches.open(shell);
  await Promise.all([cache.put('/', page), ...[...(await files.formData())].map(([at, file]) => cache.put(at, new Response(file)))]);
}

addEventListener('activate', e => e.waitUntil((async () => {
  // The browser asks for a page itself: asked for from here it wouldn't say that somebody opens one.
  await registration.navigationPreload?.[keeps ? 'enable' : 'disable']();
  const shells = (await caches.keys()).filter(name => name.startsWith('shell') && !(keeps && name === shell)), open = await clients.matchAll({ includeUncontrolled: true });
  await Promise.all(shells.slice(0, keeps && open.length ? -2 : undefined).map(name => caches.delete(name)));
  await clients.claim();
})()));

if (keeps) addEventListener('fetch', e => {
  const { request } = e, at = path(request);
  if (request.method !== 'GET' || !request.url.startsWith(location.origin)) return;
  if (frame.includes(at) || app.keeps.some(start => request.url.startsWith(location.origin + start))) e.respondWith(answer(e));
  else if (/^\/(api\/|_)/.test(at)) return;
  else e.respondWith(request.mode === 'navigate' ? page(e) : file(request));
});

const file = async request => (await caches.match(request, { cacheName: shell })) ?? (await caches.match(request)) ?? fetch(request);

// The pages just opened, some on what is kept: only what they ask next says that nobody is signed in any more.
const opened = new Set();

async function page(e) {
  opened.add(e.resultingClientId);
  const kept = (await isOpen()) && (await caches.match('/', { cacheName: shell }));
  try {
    const got = await Promise.race([e.preloadResponse.then(got => got ?? fetch(e.request)), new Promise((_, late) => kept && setTimeout(late, 5000))]);
    if (got.type === 'opaqueredirect') e.waitUntil(whose());
    if (got.status === 403) e.waitUntil(shut());
    if (!kept || !down(got)) return got;
  } catch {}
  return kept || Response.error();
}

/** What an address answered last, when it can't be asked. */
async function answer(e) {
  const { request } = e, got = await fetch(request).catch(() => undefined);
  if (got && !down(got)) {
    if (path(request) === '/_llocal/me') {
      await whose(got.clone());
      if (opened.delete(e.clientId) && got.status === 401) e.waitUntil(signIn(e.clientId));
    }
    e.waitUntil(keep(request, got.clone()));
    return got;
  }
  const kept = (await whose()) && (await caches.match(request, { cacheName: 'kept', ignoreVary: true }));
  if (!kept) return got ?? Response.error();
  (await clients.get(e.clientId))?.postMessage({ kept: true });
  return new Response(kept.body, { headers: { 'Content-Type': kept.headers.get('Content-Type'), 'X-Kept': '1' } });
}

async function signIn(id) {
  const page = await clients.get(id), { pathname, search } = new URL(page.url);
  await page.navigate(`/_llocal/login?${new URLSearchParams({ next: pathname + search })}`);
}

addEventListener('message', e => {
  const { put, answer } = e.data;
  if (put && keeps) e.waitUntil(keep(new Request(put), new Response(answer, { headers: { 'Content-Type': 'application/json' } })));
});

// What is kept is somebody's: `/whose` in it says whose, and that it is shut once nobody is signed in. Shut, it takes nothing more until they are back.
const alone = does => navigator.locks.request('kept', does), itsOwner = () => caches.match('/whose', { cacheName: 'kept' });
const isOpen = async () => (await itsOwner())?.headers.has('X-Shut') === false;

const keep = (request, got) => (got.status === 401 ? shut() : alone(async () => {
  if (!(await isOpen())) return;
  const kept = await caches.open('kept');
  await kept.delete(request, { ignoreVary: true });
  if (!got.ok) return;
  await kept.put(request, got);
  const all = (await kept.keys()).filter(one => ![...frame, '/whose'].includes(path(one)));
  await Promise.all(all.slice(0, -most).map(one => kept.delete(one)));
}));

const shut = () => alone(async () => {
  const was = await itsOwner();
  if (!was) return;
  await caches.delete('kept');
  await (await caches.open('kept')).put('/whose', new Response(was.body, { headers: { 'X-Shut': '1' } }));
});

/** Whether it is of whoever is signed in here: of anybody else nothing stays. With no connection nobody else has signed in. */
async function whose(me) {
  const got = me ?? (await fetch('/_llocal/me').catch(() => undefined)), was = await itsOwner();
  if (!was || !got || down(got)) return !!was;
  const id = got.ok ? (await got.json()).id : '', is = id === (await was.clone().text());
  if (!id) await shut();
  else if (!is) await alone(() => caches.delete('kept'));
  else if (was.headers.has('X-Shut')) await alone(async () => (await caches.open('kept')).put('/whose', new Response(id)));
  return is;
}

addEventListener('push', e => e.waitUntil(came(e.data?.json() ?? { notification: e.notification, app_badge: e.appBadge ?? undefined })));

async function came({ notification: said, back, app_badge: badge }) {
  if (badge !== undefined) navigator.setAppBadge?.(badge).catch(() => {});
  if (back) return Promise.all(back.map(async tag => (await registration.getNotifications({ tag })).forEach(one => one.close())));
  const { tag, data } = said, { title, body } = { title: said.title, body: said.body, ...(data.ask && (await words(data.ask))) };
  const before = (await registration.getNotifications({ tag }))[0]?.data.lines ?? [], lines = [...before.filter(line => line !== body), body].slice(-4);
  await registration.showNotification(title, { body: lines.join('\n'), tag, renotify: true, icon: '/icon-192.png', badge: '/icon-mark.png', data: { ...data, lines } });
  for (const one of await clients.matchAll({ includeUncontrolled: true })) one.postMessage({ came: tag });
}

const words = at => fetch(at, { signal: AbortSignal.timeout(5000) }).then(got => (got.ok ? got.json() : {})).catch(() => ({}));

addEventListener('notificationclick', e => {
  e.notification.close();
  e.waitUntil(open(e.notification.data.page));
});

async function open(page) {
  const all = (await clients.matchAll({ type: 'window' })).filter(one => !path(one).startsWith('/_'));
  const one = all.find(one => one.focused) ?? all.find(one => one.visibilityState === 'visible') ?? all[0];
  if (!one) return clients.openWindow(page);
  one.postMessage({ open: page });
  await one.focus();
}
