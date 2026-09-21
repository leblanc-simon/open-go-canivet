(function () {
    'use strict';

    const dataNode = document.getElementById('inscriptions-data');
    if (!dataNode) return;

    const raw = JSON.parse(dataNode.dataset.payload || '{}');
    const inscriptions = raw.inscriptions || [];
    const raceLabels = raw.race_labels || {};

    const eventId = document.querySelector('nav.tabs a.tab-active')?.getAttribute('href') || '';
    const storageKey = 'canivet.inscriptions.cols.' + eventId;
    // Extrait l'ID brut depuis "/events/<id>/inscriptions" pour bâtir les URLs Consigner.
    const eventIdBare = (eventId.match(/^\/events\/([^/]+)/) || [])[1] || '';

    const columns = [
        { key: 'consigner',                 label: '⚠ Consigner',   type: 'action', report: true,  get: r => r.dossard,
          href: r => `/events/${eventIdBare}/inscriptions/${r.dossard}/consigner`, linkLabel: '⚠ Consigner' },
        { key: 'dossard',                   label: 'Dossard',       type: 'num',  report: true,  get: r => r.dossard },
        { key: 'nom',                       label: 'Nom',           type: 'text', report: true,  get: r => r.nom || '' },
        { key: 'prenom',                    label: 'Prénom',        type: 'text', report: true,  get: r => r.prenom || '' },
        { key: 'genre',                     label: 'Genre',         type: 'text', report: true,  get: r => r.genre || '' },
        { key: 'course',                    label: 'Course',        type: 'text', report: true,
          get: r => raceLabels[r.course_code] || r.course_raw || r.course_code || '' },
        { key: 'course_code',               label: 'Code course',   type: 'text', report: false, get: r => r.course_code || '' },
        { key: 'course_raw',                label: 'Course brute',  type: 'text', report: false, get: r => r.course_raw || '' },
        { key: 'date_naissance',            label: 'Né(e) le',      type: 'text', report: true,  get: r => r.date_naissance || '' },
        { key: 'categorie',                 label: 'Catégorie',     type: 'text', report: true,  get: r => r.categorie || '' },
        { key: 'categorie_handisport',      label: 'Handisport',    type: 'text', report: false, get: r => r.categorie_handisport || '' },
        { key: 'chien_nom',                 label: 'Chien',         type: 'text', report: true,  get: r => r.chien_nom || '' },
        { key: 'chien_race',                label: 'Race',          type: 'text', report: true,  get: r => r.chien_race || '' },
        { key: 'chien_puce',                label: 'Puce',          type: 'text', report: true,  get: r => r.chien_puce || '' },
        { key: 'chien_puce_normalisee',     label: 'Puce 15 ch.',   type: 'text', report: false, get: r => r.chien_puce_normalisee || '' },
        { key: 'chien_date_naissance',      label: 'Chien né le',   type: 'text', report: true,  get: r => r.chien_date_naissance || '' },
        { key: 'chien_sexe',                label: 'Sexe chien',    type: 'text', report: false, get: r => r.chien_sexe || '' },
        { key: 'club',                      label: 'Club',          type: 'text', report: true,  get: r => r.club || '' },
        { key: 'region',                    label: 'Région',        type: 'text', report: false, get: r => r.region || '' },
        { key: 'federation',                label: 'Fédération',    type: 'text', report: true,  get: r => r.federation || '' },
        { key: 'licence',                   label: 'Licence',       type: 'text', report: true,  get: r => r.licence || '' },
        { key: 'licence_validee',           label: 'Lic. val.',     type: 'bool', report: true,  get: r => !!r.licence_validee },
        { key: 'certificat_medical_valide', label: 'CM val.',       type: 'bool', report: true,  get: r => !!r.certificat_medical_valide },
        { key: 'vaccins_valides',           label: 'Vaccins val.',  type: 'bool', report: true,  get: r => !!r.vaccins_valides },
        { key: 'accompagnateur',            label: 'Accompagnateur',type: 'text', report: true,  get: r => r.accompagnateur || '' },
        { key: 'puce',                      label: 'Puce coureur',  type: 'text', report: false, get: r => r.puce || '' },
        { key: 'regle',                     label: 'Réglé',         type: 'bool', report: false, get: r => !!r.regle },
        { key: 'montant',                   label: 'Montant',       type: 'num',  report: false, get: r => r.montant || 0 },
        { key: 'adresse',                   label: 'Adresse',       type: 'text', report: false, get: r => r.adresse || '' },
        { key: 'additional',                label: 'Cpl. adresse',  type: 'text', report: false, get: r => r.additional || '' },
        { key: 'code_postal',               label: 'CP',            type: 'text', report: false, get: r => r.code_postal || '' },
        { key: 'ville',                     label: 'Ville',         type: 'text', report: false, get: r => r.ville || '' },
        { key: 'pays',                      label: 'Pays',          type: 'text', report: false, get: r => r.pays || '' },
        { key: 'telephone',                 label: 'Téléphone',     type: 'text', report: false, get: r => r.telephone || '' },
        { key: 'email',                     label: 'Email',         type: 'text', report: false, get: r => r.email || '' },
        { key: 'date_inscription',          label: 'Inscrit le',    type: 'text', report: false,
          get: r => r.date_inscription ? r.date_inscription.substring(0, 10) : '' },
    ];

    const byKey = Object.fromEntries(columns.map(c => [c.key, c]));
    const defaultVisible = () => new Set(columns.filter(c => c.report).map(c => c.key));

    let visible = loadVisible() || defaultVisible();
    const filters = {};
    let sortKey = 'dossard';
    let sortDir = 1; // 1 asc, -1 desc

    const togglesEl = document.getElementById('col-toggles');
    const headEl = document.getElementById('inscriptions-head');
    const filtersEl = document.getElementById('inscriptions-filters');
    const bodyEl = document.getElementById('inscriptions-body');
    const visibleEl = document.getElementById('rows-visible');
    const totalEl = document.getElementById('rows-total');
    const colCountEl = document.getElementById('col-count');

    buildToggles();
    renderAll();

    document.getElementById('col-default').addEventListener('click', () => {
        visible = defaultVisible();
        saveVisible();
        buildToggles();
        renderAll();
    });
    document.getElementById('col-all').addEventListener('click', () => {
        visible = new Set(columns.map(c => c.key));
        saveVisible();
        buildToggles();
        renderAll();
    });
    document.getElementById('col-none').addEventListener('click', () => {
        visible = new Set();
        saveVisible();
        buildToggles();
        renderAll();
    });
    document.getElementById('filter-clear').addEventListener('click', () => {
        for (const k of Object.keys(filters)) delete filters[k];
        filtersEl.querySelectorAll('input').forEach(i => { i.value = ''; });
        renderBody();
    });

    function buildToggles() {
        togglesEl.innerHTML = '';
        for (const col of columns) {
            const label = document.createElement('label');
            label.className = 'col-toggle';
            const cb = document.createElement('input');
            cb.type = 'checkbox';
            cb.checked = visible.has(col.key);
            cb.addEventListener('change', () => {
                if (cb.checked) visible.add(col.key);
                else visible.delete(col.key);
                saveVisible();
                renderHead();
                renderBody();
                updateColCount();
            });
            label.appendChild(cb);
            label.appendChild(document.createTextNode(' ' + col.label));
            togglesEl.appendChild(label);
        }
        updateColCount();
    }

    function updateColCount() {
        colCountEl.textContent = visible.size + ' / ' + columns.length;
    }

    function renderAll() {
        renderHead();
        renderBody();
    }

    function renderHead() {
        const visCols = columns.filter(c => visible.has(c.key));
        headEl.innerHTML = '';
        filtersEl.innerHTML = '';
        for (const col of visCols) {
            const th = document.createElement('th');
            th.dataset.key = col.key;
            if (col.type === 'action') {
                th.textContent = col.label;
            } else {
                th.className = 'sortable';
                let marker = '';
                if (sortKey === col.key) marker = sortDir > 0 ? ' ▲' : ' ▼';
                th.textContent = col.label + marker;
                th.addEventListener('click', () => {
                    if (sortKey === col.key) sortDir = -sortDir;
                    else { sortKey = col.key; sortDir = 1; }
                    renderHead();
                    renderBody();
                });
            }
            headEl.appendChild(th);

            const fth = document.createElement('th');
            fth.className = 'filter-cell';
            if (col.type !== 'action') {
                const inp = document.createElement('input');
                inp.type = 'text';
                inp.placeholder = 'filtrer…';
                inp.value = filters[col.key] || '';
                inp.addEventListener('input', () => {
                    filters[col.key] = inp.value;
                    renderBody();
                });
                fth.appendChild(inp);
            }
            filtersEl.appendChild(fth);
        }
    }

    function renderBody() {
        const visCols = columns.filter(c => visible.has(c.key));
        const filtered = inscriptions.filter(row => {
            for (const key of Object.keys(filters)) {
                const needle = (filters[key] || '').trim().toLowerCase();
                if (!needle) continue;
                const col = byKey[key];
                if (!col) continue;
                const v = formatForFilter(col, col.get(row));
                if (!v.toLowerCase().includes(needle)) return false;
            }
            return true;
        });

        const col = byKey[sortKey];
        if (col) {
            filtered.sort((a, b) => {
                const va = col.get(a), vb = col.get(b);
                return compare(va, vb, col.type) * sortDir;
            });
        }

        bodyEl.innerHTML = '';
        const frag = document.createDocumentFragment();
        for (const row of filtered) {
            const tr = document.createElement('tr');
            for (const c of visCols) {
                const td = document.createElement('td');
                if (c.type === 'action' && c.href) {
                    const a = document.createElement('a');
                    a.href = c.href(row);
                    a.className = 'row-consigner-link';
                    a.textContent = c.linkLabel || c.label;
                    td.appendChild(a);
                } else {
                    const v = c.get(row);
                    td.textContent = formatForDisplay(c, v);
                    if (c.type === 'num') td.className = 'td-num';
                    if (c.type === 'bool') td.className = 'td-bool ' + (v ? 'bool-yes' : 'bool-no');
                    // Un dossard provisoire n'est pas celui qui sera porté le jour J.
                    if (c.key === 'dossard' && row.dossard_temporaire) {
                        td.classList.add('td-dossard-temp');
                        td.title = 'Dossard provisoire attribué à l’import';
                    }
                }
                tr.appendChild(td);
            }
            frag.appendChild(tr);
        }
        bodyEl.appendChild(frag);

        visibleEl.textContent = filtered.length;
        totalEl.textContent = inscriptions.length;
    }

    function compare(a, b, type) {
        if (type === 'num') return (Number(a) || 0) - (Number(b) || 0);
        if (type === 'bool') return (a ? 1 : 0) - (b ? 1 : 0);
        return String(a).localeCompare(String(b), 'fr', { numeric: true, sensitivity: 'base' });
    }

    function formatForDisplay(col, v) {
        if (col.type === 'bool') return v ? '✓' : '—';
        if (col.type === 'num' && col.key === 'montant') {
            if (!v) return '';
            return Number(v).toFixed(2).replace('.', ',') + ' €';
        }
        return v == null ? '' : String(v);
    }

    function formatForFilter(col, v) {
        if (col.type === 'bool') return v ? 'oui ✓' : 'non —';
        return v == null ? '' : String(v);
    }

    function loadVisible() {
        try {
            const s = localStorage.getItem(storageKey);
            if (!s) return null;
            const arr = JSON.parse(s);
            if (!Array.isArray(arr)) return null;
            return new Set(arr.filter(k => byKey[k]));
        } catch (_) { return null; }
    }

    function saveVisible() {
        try {
            localStorage.setItem(storageKey, JSON.stringify([...visible]));
        } catch (_) { /* ignore */ }
    }
})();
