// Utilitaires globaux.
(function () {
    'use strict';

    // Confirmation de soumission via data-confirm (remplace onsubmit inline,
    // interdit par la CSP script-src 'self').
    document.addEventListener('submit', function (e) {
        const form = e.target;
        if (!(form instanceof HTMLFormElement)) return;
        const message = form.getAttribute('data-confirm');
        if (message && !window.confirm(message)) e.preventDefault();
    });
})();
