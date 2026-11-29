// What a page is before it is a document: in its light theme, whatever the machine that draws it prefers. Paper is
// white, and a mail program's window is its reader's to colour. Cloudflare's browser runs this in the page once it
// has loaded (the app's browser binding); the theme itself is gsxui's, and this chooses nothing else.
document.documentElement.classList.remove("dark");
