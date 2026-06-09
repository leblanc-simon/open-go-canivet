(function () {
    'use strict';
    const btn = document.getElementById('btn-copy');
    if (!btn) return;
    btn.addEventListener('click', async () => {
        const inp = document.getElementById('share-url-input');
        if (!inp) return;
        const url = inp.value;
        try {
            await navigator.clipboard.writeText(url);
            btn.textContent = '✓ Copié';
            setTimeout(() => btn.textContent = 'Copier', 1500);
        } catch {
            inp.select();
            document.execCommand('copy');
        }
    });
})();
