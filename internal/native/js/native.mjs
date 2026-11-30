// htmx's boost as Hotwire Native's window.Turbo. In the app's own phone app (Hotwire Native, which says so in its user
// agent), the app decides every visit: a link, a redirect and Back are proposed to it, it pushes, replaces or presents
// a screen, and asks the page for it. htmx fetches the page and swaps it in, as a link in a browser does. Elsewhere
// this does nothing.
//
// The contract is the one Hotwire Native's own script (turbo.js) calls: Turbo.registerAdapter, Turbo.navigator
// (startVisit, restorationIdentifier, location, locationWithActionIsSamePage, view.scrollToAnchorFromLocation) and
// Turbo.session (clearCache, view.cacheSnapshot), with a visit that is asked to issueRequest, changeHistory,
// loadCachedSnapshot, loadResponse and cancel, and tells the adapter how it went.
if (/Hotwire Native (iOS|Android);/.test(navigator.userAgent) && !window.Turbo) {
  let adapter = null;
  let count = 0;
  let rendering = null;
  const restorationIdentifier = Math.random().toString(36).slice(2);
  const absolute = (u) => new URL(u, location.href);

  // The app's bar shows a page's title as the page is in place (document.title): there, what the page is, its
  // heading, which the page then leaves out. The title search engines read is the browser's. htmx sets the title
  // a page came with just after it puts the page in place (ctx.title), so it is given the heading too.
  const titled = (ctx) => {
    const heading = document.querySelector("h1")?.textContent.trim();
    if (!heading) return;
    document.title = heading;
    if (ctx) ctx.title = heading;
  };

  const fail = (visit, status) => {
    adapter.visitRequestFailedWithStatusCode(visit, status);
    adapter.visitRequestFinished(visit);
  };

  // The page, asked as a link of the app asks for it (app.Body's boost): the answer is the whole page.
  const request = (visit) => {
    adapter.visitRequestStarted(visit);
    const ask = () =>
      fetch(visit.location.href, {
        credentials: "same-origin",
        headers: { "HX-Request": "true", "HX-Boosted": "true", "HX-Target": "body", "HX-Current-URL": location.href, Accept: "text/html" },
      })
        .then(async (res) => {
          if (visit.canceled) return;
          // A redirect (app.Redirect) is followed within the visit, as a browser follows one. Its address is the
          // header, or its path where it says more (htmx's JSON form: a redirect that replaces).
          const to = res.headers.get("HX-Location");
          if (to) {
            visit.location = absolute(to.startsWith("{") ? JSON.parse(to).path : to);
            return ask();
          }
          // A page that must be a page load (FullLoad), or an answer that is no page: the app loads it again.
          if (res.headers.get("HX-Redirect")) {
            adapter.visitRequestFinished(visit);
            adapter.pageInvalidated();
            return;
          }
          if (!(res.headers.get("Content-Type") || "").includes("text/html")) return fail(visit, -2);
          visit.html = await res.text();
          visit.status = res.status;
          adapter.visitRequestCompleted(visit); // the app asks for loadResponse
          adapter.visitRequestFinished(visit);
        })
        .catch(() => fail(visit, 0));
    ask();
  };

  // htmx puts the page in place, as a link does, from the answer already fetched.
  const render = (visit) => {
    rendering = visit;
    const history = visit.action === "advance" ? { push: "true" } : { replace: "true" };
    htmx.ajax("GET", visit.location.pathname + visit.location.search, { target: "body", swap: "outerHTML", ...history });
  };

  document.addEventListener("htmx:before:request", (e) => {
    const ctx = e.detail.ctx;
    if (ctx.native || ctx.target !== document.body || ctx.request.method !== "GET") return;
    if (rendering) {
      const visit = rendering;
      ctx.native = visit;
      ctx.fetch = () => Promise.resolve(new Response(visit.html, { status: visit.status, headers: { "Content-Type": "text/html; charset=utf-8" } }));
      return;
    }
    if (!adapter) return;
    // A link, Back or a redirect of the page's own: the app decides where it goes. One that takes the page's place in
    // history (htmx's replace: landing after signing in) takes its screen's place in the app too.
    e.preventDefault();
    adapter.visitProposedToLocation(absolute(ctx.request.action), { action: ctx.replace ? "replace" : "advance" });
  });

  document.addEventListener("htmx:after:swap", (e) => {
    const visit = e.detail.ctx.native;
    if (!visit || visit !== rendering) return;
    rendering = null;
    titled(e.detail.ctx);
    // A page put in place starts at its top, as one loaded does: the app has one web view for a tab's screens, and
    // the last page's scroll (the phone scrolls a field into view above its keyboard) would put the next one's top
    // under the app's bar. Back is Turbo's restore, which keeps it.
    if (visit.action !== "restore") window.scrollTo(0, 0);
    adapter.visitRendered(visit);
    adapter.visitCompleted(visit);
  });

  window.Turbo = {
    registerAdapter(a) {
      adapter = a;
    },
    navigator: {
      restorationIdentifier,
      get location() {
        return absolute(location.href);
      },
      locationWithActionIsSamePage(url) {
        const u = absolute(url);
        return u.pathname === location.pathname && u.search === location.search && u.hash !== "";
      },
      view: {
        scrollToAnchorFromLocation(url) {
          document.getElementById(absolute(url).hash.slice(1))?.scrollIntoView();
        },
      },
      startVisit(loc, _restorationIdentifier, options = {}) {
        const visit = {
          identifier: "v" + ++count,
          location: absolute(loc),
          action: options.action || "advance",
          restorationIdentifier,
          isPageRefresh: false,
          hasCachedSnapshot: () => false,
          issueRequest: () => request(visit),
          changeHistory() {},
          loadCachedSnapshot() {},
          loadResponse: () => render(visit),
          cancel() {
            visit.canceled = true;
          },
        };
        adapter.visitStarted(visit);
      },
    },
    session: { clearCache() {}, view: { cacheSnapshot() {} } },
  };
  titled();
  // Hotwire Native's script waits for this when it came before Turbo did.
  document.dispatchEvent(new Event("turbo:load"));
}
