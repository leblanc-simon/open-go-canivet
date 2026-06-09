// Interactivité du rapport : cases à cocher, commentaires inline, filtre
// "masquer les traités", WS temps réel + dégradation gracieuse.
// Configuré par le template : data-attributes sur #report-root.
(function () {
    'use strict';

    const printBtn = document.getElementById('print-btn');
    if (printBtn) printBtn.addEventListener('click', () => window.print());

    const root = document.getElementById('report-root');
    if (!root) return;

    const eventId = root.dataset.eventId;
    const publicToken = root.dataset.publicToken || '';
    const stateURL = root.dataset.stateUrl;
    const reportURL = root.dataset.reportUrl;
    const wsPath = root.dataset.wsPath;

    const banner = document.getElementById('ws-banner');

    function setBanner(state) {
        if (!banner) return;
        if (state === 'open') {
            banner.hidden = true;
            banner.className = 'ws-banner';
            banner.textContent = '';
        } else if (state === 'reconnecting' || state === 'closed') {
            banner.hidden = false;
            banner.className = 'ws-banner ws-banner-warn';
            banner.textContent = '⚠ Connexion temps réel perdue — tentative de reconnexion automatique.';
        }
    }

    function setInvalidated() {
        if (!banner) return;
        banner.hidden = false;
        banner.className = 'ws-banner ws-banner-info';
        banner.innerHTML = 'ℹ Les référentiels ont changé. <button type="button" class="btn btn-ghost" id="btn-refresh">Rafraîchir le rapport</button>';
        const btn = document.getElementById('btn-refresh');
        if (btn) btn.addEventListener('click', () => window.location.reload());
    }

    async function postState(row) {
        const payload = {
            check_type: row.dataset.checkType,
            item_key: row.dataset.itemKey,
            checked: row.querySelector('input.state-check').checked,
            comment: row.querySelector('textarea.state-comment')?.value?.trim() || '',
        };
        try {
            const r = await fetch(stateURL, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(payload),
            });
            if (!r.ok) throw new Error('HTTP ' + r.status);
            applyRowState(row, payload.checked, payload.comment);
        } catch (err) {
            console.warn('state save failed', err);
        }
    }

    function applyRowState(row, checked, comment) {
        row.classList.toggle('row-done', !!checked);
        const cb = row.querySelector('input.state-check');
        if (cb && cb.checked !== !!checked) cb.checked = !!checked;
        const ta = row.querySelector('textarea.state-comment');
        if (ta && ta.value !== (comment || '')) ta.value = comment || '';
        updateSectionCount(row.closest('.report-section'));
    }

    function updateSectionCount(section) {
        if (!section) return;
        const rows = section.querySelectorAll('tbody tr[data-item-key]');
        let done = 0;
        rows.forEach((r) => { if (r.classList.contains('row-done')) done++; });
        const badge = section.querySelector('.section-count');
        if (badge) badge.textContent = rows.length + ' élément' + (rows.length > 1 ? 's' : '') + ' · ' + done + ' traité' + (done > 1 ? 's' : '');
    }

    function findRow(checkType, itemKey) {
        return root.querySelector('tr[data-check-type="' + cssEscape(checkType) + '"][data-item-key="' + cssEscape(itemKey) + '"]');
    }

    function cssEscape(s) {
        return (s + '').replace(/[^a-zA-Z0-9_-]/g, (c) => '\\' + c);
    }

    // Event bindings
    root.addEventListener('change', (e) => {
        const target = e.target;
        if (target.matches('input.state-check')) {
            const row = target.closest('tr[data-item-key]');
            if (row) postState(row);
        }
    });
    root.addEventListener('blur', (e) => {
        const target = e.target;
        if (target.matches('textarea.state-comment')) {
            const row = target.closest('tr[data-item-key]');
            if (row) postState(row);
        }
    }, true);

    // Filtre "masquer les traités"
    const filterToggle = document.getElementById('filter-done');
    if (filterToggle) {
        const apply = () => {
            root.classList.toggle('hide-done', filterToggle.checked);
        };
        filterToggle.addEventListener('change', apply);
        apply();
    }

    // Initialisation des compteurs par section
    root.querySelectorAll('.report-section').forEach(updateSectionCount);

    // WS
    if (wsPath && window.Canivet && window.Canivet.connectWS) {
        window.Canivet.connectWS(wsPath, {
            onStatus: setBanner,
            onMessage: (type, payload) => {
                if (type === 'state_updated' && payload) {
                    const row = findRow(payload.check_type, payload.item_key);
                    if (row) applyRowState(row, payload.checked, payload.comment || '');
                } else if (type === 'report_invalidated') {
                    setInvalidated();
                }
            },
        });
    }
})();
