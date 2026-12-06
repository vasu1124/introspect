// Theme picker (the <select id="theme-select"> in tmpl/layout.html).
//
// A theme is just a value of <html data-theme="...">; css/theme-sketch.css
// only applies while data-theme="sketch". The choice is remembered in the
// browser's localStorage. A small inline script in layout.html applies the
// saved theme before the page is drawn, so the page doesn't flash dark first.
(function () {
    const storageKey = 'introspect-theme';
    const select = document.getElementById('theme-select');
    if (!select) {
        return;
    }

    select.value = document.documentElement.dataset.theme || 'dark';

    select.addEventListener('change', () => {
        document.documentElement.dataset.theme = select.value;
        try {
            localStorage.setItem(storageKey, select.value);
        } catch (e) {
            // Storage can be blocked (private mode); the theme still applies to this page.
        }
    });
})();
