// toc.js lists a long page's sections beside it: a link to each
// <section id> under the <article> that has its h2. Built here rather
// than in each template, so a page only needs ids on its sections.
(() => {
	const art = document.querySelector("article.about");
	if (!art) return;
	const secs = [...art.querySelectorAll("section[id] > h2")];
	if (secs.length < 4) return;
	const nav = document.createElement("nav");
	nav.className = "toc";
	nav.setAttribute("aria-label", "On this page");
	const ul = document.createElement("ul");
	for (const h of secs) {
		const a = document.createElement("a");
		a.href = "#" + h.parentElement.id;
		a.textContent = h.textContent;
		const li = document.createElement("li");
		li.append(a);
		ul.append(li);
	}
	nav.append(ul);
	art.prepend(nav);
	art.classList.add("has-toc");
})();
