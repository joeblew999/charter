// What a page becomes before it is sent as a message: every style the browser worked out is written onto the
// element it is of, with colours as plain red, green and blue, and what a mail program drops is taken out. A mail
// program is no browser: it follows no stylesheet link, knows no CSS variable and runs no script, so a page is
// drawn by a browser (Cloudflare's, the app's browser binding) and this runs in it, once, as the page has loaded.
// It decides nothing about what the page says or how it looks: the page does.
(() => {
	const canvas = document.createElement("canvas");
	canvas.width = canvas.height = 1;
	const pen = canvas.getContext("2d", { willReadFrequently: true });
	// A colour as a mail program reads one, "" for none at all.
	const plain = colour => {
		pen.clearRect(0, 0, 1, 1);
		pen.fillStyle = "#000";
		pen.fillStyle = colour;
		pen.fillRect(0, 0, 1, 1);
		const [r, g, b, a] = pen.getImageData(0, 0, 1, 1).data;
		if (a === 0) return "";
		return a === 255 ? `rgb(${r}, ${g}, ${b})` : `rgba(${r}, ${g}, ${b}, ${(a / 255).toFixed(2)})`;
	};
	const sides = ["top", "right", "bottom", "left"];
	const kept = [
		"display", "font-family", "font-size", "font-weight", "font-style", "line-height", "letter-spacing", "text-align",
		"text-transform", "white-space", "vertical-align", "list-style-type", "max-width", "border-collapse",
		// How a row or a column of things is laid out. Mail programs that draw with a browser's engine follow these
		// (Gmail, Apple Mail, Outlook on the web and on a phone); Outlook for Windows draws with Word's, and stacks
		// them: a page that is to be a message reads well stacked.
		"flex-direction", "flex-wrap", "align-items", "justify-content", "row-gap", "column-gap", "flex-grow", "grid-template-columns",
		...sides.map(side => `padding-${side}`),
		...sides.map(side => `margin-${side}`),
		"border-top-left-radius", "border-top-right-radius", "border-bottom-right-radius", "border-bottom-left-radius",
	];
	const all = [document.body, ...document.body.querySelectorAll("*")];
	const styles = all.map(element => {
		const computed = getComputedStyle(element);
		if (computed.display === "none") return null;
		const style = [];
		// A block set in the middle of what it is in has the same space at both sides, worked out for this window: a
		// mail program's window is another, so it is said as the middle.
		const middle = computed.display !== "inline" && computed.marginLeft !== "0px" && computed.marginLeft === computed.marginRight;
		for (const name of kept) {
			const value = computed.getPropertyValue(name);
			if (middle && (name === "margin-left" || name === "margin-right")) continue;
			if (value && value !== "normal" && value !== "none" && value !== "0px" && value !== "auto") style.push(`${name}: ${value}`);
		}
		if (middle) style.push("margin-left: auto", "margin-right: auto");
		// What sits in a line and has a height of its own (a button, a badge) keeps it: its words are set in the
		// middle of that height, which a mail program does with the line's.
		if (computed.display === "inline-flex" || computed.display === "inline-block") {
			style.push(`height: ${computed.height}`, `line-height: ${computed.height}`, "display: inline-block", "box-sizing: border-box");
		}
		const colour = plain(computed.color);
		if (colour) style.push(`color: ${colour}`);
		const background = plain(computed.backgroundColor);
		if (background) style.push(`background-color: ${background}`);
		for (const side of sides) {
			const width = computed.getPropertyValue(`border-${side}-width`);
			const kind = computed.getPropertyValue(`border-${side}-style`);
			if (width !== "0px" && kind !== "none") style.push(`border-${side}: ${width} ${kind} ${plain(computed.getPropertyValue(`border-${side}-color`)) || "transparent"}`);
		}
		// A link says so either way: a mail program underlines one that says nothing.
		if (computed.textDecorationLine !== "none" || element.tagName === "A") style.push(`text-decoration: ${computed.textDecorationLine}`);
		return style.join("; ");
	});
	// The styles are read while the page still has its stylesheets; then what a mail program drops goes.
	// Also a drawing in the page's own markup (an icon), which Gmail takes out, and what is there to be pressed.
	for (const gone of document.querySelectorAll("script, link, style, template, noscript, meta[http-equiv], [hidden], dialog:not([open]), svg, button, form, input, select, textarea")) gone.remove();
	// Of what is above the page, a message has its language, its direction and its title.
	for (const attribute of [...document.documentElement.attributes]) {
		if (attribute.name !== "lang" && attribute.name !== "dir") document.documentElement.removeAttribute(attribute.name);
	}
	for (const above of [...document.head.children]) {
		if (above.tagName !== "TITLE" && !above.hasAttribute("charset")) above.remove();
	}
	all.forEach((element, i) => {
		if (!element.isConnected) return;
		if (styles[i] === null) return element.remove();
		for (const attribute of [...element.attributes]) {
			const name = attribute.name;
			if (name === "class" || name === "id" || name.startsWith("data-") || name.startsWith("hx-") || name.startsWith("on") || name.startsWith("aria-")) element.removeAttribute(name);
		}
		element.setAttribute("style", styles[i]);
		// A link leads somewhere whoever reads it, wherever: its whole address.
		if (element.tagName === "A" && element.href) element.setAttribute("href", element.href);
		if (element.tagName === "IMG" && element.src) element.setAttribute("src", element.src);
	});
})();
