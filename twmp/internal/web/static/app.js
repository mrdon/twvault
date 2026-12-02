// twmp's only script. Pages work without it; it just asks before
// destructive admin actions. Kept as a file (not inline) so the CSP can
// forbid inline scripts entirely.
document.addEventListener("submit", function (e) {
	var msg = e.target.getAttribute("data-confirm");
	if (msg && !window.confirm(msg)) {
		e.preventDefault();
	}
});
