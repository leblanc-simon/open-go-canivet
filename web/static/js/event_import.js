(function () {
    'use strict';

    const form = document.getElementById('import-form');
    if (!form) return;

    const fileInput = document.getElementById('import-file');
    const mappingInput = document.getElementById('import-mapping');
    const tempInput = document.getElementById('import-temp-dossards');
    const zone = document.getElementById('import-mapping-zone');
    const renumberInput = document.getElementById('import-renumber');
    const renumberZone = document.getElementById('import-renumber-zone');
    const submitBtn = form.querySelector('button[type="submit"]');
    const inspectURL = form.dataset.inspectUrl;
    const renumberURL = form.dataset.renumberUrl;
    const provisoryCount = parseInt(form.dataset.provisory || '0', 10);

    const IGNORE = '';
    let inspection = null;
    let nodes = null; // conteneurs persistants, pour ne pas reconstruire les selects
    // colonne (index) -> clé de champ ; c'est la vue de travail, l'inverse du
    // mapping serveur (champ -> colonne), plus naturelle pour un select par colonne.
    let assignment = new Map();
    let plan = null;              // plan de rattachement renvoyé par le serveur
    let acceptedPairs = new Set(); // dossards provisoires retenus (clé = "from")

    fileInput.addEventListener('change', function () {
        if (!fileInput.files || !fileInput.files.length) {
            reset();
            return;
        }
        inspect(null);
    });

    form.addEventListener('submit', function () {
        mappingInput.value = inspection ? JSON.stringify(toServerMapping()) : '';
        renumberInput.value = plan ? JSON.stringify(selectedPairs()) : '';
    });

    function reset() {
        inspection = null;
        nodes = null;
        assignment = new Map();
        mappingInput.value = '';
        zone.hidden = true;
        zone.textContent = '';
        resetRenumber();
        setSubmitEnabled(true);
    }

    function resetRenumber() {
        plan = null;
        acceptedPairs = new Set();
        renumberInput.value = '';
        renumberZone.hidden = true;
        renumberZone.textContent = '';
    }

    function selectedPairs() {
        return (plan.pairs || []).filter(p => acceptedPairs.has(p.from));
    }

    function setSubmitEnabled(enabled) {
        if (!submitBtn) return;
        submitBtn.disabled = !enabled;
        submitBtn.title = enabled ? '' : 'Corriger la correspondance des colonnes avant d’importer';
    }

    function toServerMapping() {
        const out = {};
        assignment.forEach((field, index) => {
            if (field !== IGNORE) out[field] = index;
        });
        return out;
    }

    function inspect(overrideMapping) {
        const body = new FormData();
        body.append('file', fileInput.files[0]);
        if (overrideMapping) body.append('mapping', JSON.stringify(overrideMapping));

        renderBusy();
        fetch(inspectURL, { method: 'POST', body: body, credentials: 'same-origin' })
            .then(resp => resp.json().then(payload => ({ ok: resp.ok, payload: payload })))
            .then(({ ok, payload }) => {
                if (!ok) {
                    renderError(payload.error || 'lecture du fichier impossible');
                    return;
                }
                const firstLoad = inspection === null;
                inspection = payload;
                if (firstLoad) {
                    assignment = new Map();
                    (payload.columns || []).forEach(col => assignment.set(col.index, col.field || IGNORE));
                    if (payload.without_dossard > 0) tempInput.checked = true;
                }
                render(firstLoad);
                maybeLoadRenumberPlan();
            })
            .catch(err => renderError(err.message));
    }

    function renderBusy() {
        if (nodes) return; // rafraîchissement d'aperçu : ne pas vider l'écran sous le curseur
        zone.hidden = false;
        zone.textContent = '';
        zone.appendChild(el('p', 'muted', 'Lecture du fichier…'));
    }

    function renderError(message) {
        nodes = null;
        zone.hidden = false;
        zone.textContent = '';
        zone.appendChild(el('div', 'flash flash-error', message));
        // L'inspection a échoué : on laisse tenter l'import, le serveur tranchera.
        setSubmitEnabled(true);
    }

    // rebuild=false ne rafraîchit que le résumé, les alertes et l'aperçu : les
    // selects restent en place, sinon changer une valeur ferait perdre le focus.
    function render(rebuild) {
        zone.hidden = false;
        if (rebuild || !nodes) {
            zone.textContent = '';
            nodes = {
                summary: el('div'),
                problems: el('div'),
                mapping: document.createElement('details'),
                preview: el('div')
            };
            nodes.mapping.className = 'import-mapping';
            nodes.mapping.appendChild(el('summary', null, 'Correspondance des colonnes'));
            nodes.mapping.appendChild(mappingTable());
            zone.appendChild(nodes.summary);
            zone.appendChild(nodes.problems);
            zone.appendChild(nodes.mapping);
            zone.appendChild(nodes.preview);
        }

        nodes.summary.textContent = '';
        nodes.summary.appendChild(summary());

        const problems = validate();
        nodes.problems.textContent = '';
        problems.forEach(p => nodes.problems.appendChild(el('div', 'flash flash-error', p)));
        if (rebuild) {
            nodes.mapping.open = problems.length > 0 || inspection.mapping_source !== 'header';
        }

        setSubmitEnabled(problems.length === 0);

        nodes.preview.textContent = '';
        nodes.preview.appendChild(previewTable());
    }

    function summary() {
        const box = el('div', 'import-summary');
        const sourceLabel = {
            header: 'colonnes reconnues par leur en-tête',
            position: 'en-tête non reconnue — repli sur les positions du format standard',
            manual: 'correspondance modifiée manuellement'
        }[inspection.mapping_source] || inspection.mapping_source;

        box.appendChild(el('p', null,
            `Onglet « ${inspection.sheet_name} », en-tête ligne ${inspection.header_row}, ` +
            `${inspection.columns.length} colonne(s), ${inspection.data_rows} ligne(s) de données.`));
        box.appendChild(el('p', 'muted', sourceLabel));

        if (inspection.without_dossard > 0) {
            const msg = inspection.with_dossard === 0
                ? `Aucune ligne ne porte de dossard.`
                : `${inspection.without_dossard} ligne(s) sans dossard sur ${inspection.data_rows}.`;
            box.appendChild(el('p', 'warn', msg + (tempInput.checked
                ? ' Des numéros provisoires seront attribués.'
                : ' Ces lignes seront écartées — cocher l’option ci-dessus pour les conserver.')));
        }
        if (inspection.unknown_headers && inspection.unknown_headers.length) {
            const names = inspection.unknown_headers
                .map(u => `${columnName(u.index)} « ${u.header} »`).join(', ');
            box.appendChild(el('p', 'muted', 'Colonnes non utilisées : ' + names));
        }
        return box;
    }

    function validate() {
        const out = [];
        const required = (inspection.fields || []).filter(f => f.required);
        const used = new Set();
        const dupes = new Set();
        assignment.forEach(field => {
            if (field === IGNORE) return;
            if (used.has(field)) dupes.add(field); else used.add(field);
        });
        const missing = required.filter(f => !used.has(f.key)).map(f => f.label);
        if (missing.length) out.push('Champ obligatoire sans colonne : ' + missing.join(', '));
        if (dupes.size) {
            const labels = Array.from(dupes).map(k => labelOf(k));
            out.push('Champ affecté à plusieurs colonnes : ' + labels.join(', '));
        }
        return out;
    }

    function mappingTable() {
        const table = el('table', 'data-table import-mapping-table');
        const thead = document.createElement('thead');
        thead.appendChild(row('th', ['Colonne', 'En-tête du fichier', 'Exemples', 'Champ cible']));
        table.appendChild(thead);

        const tbody = document.createElement('tbody');
        (inspection.columns || []).forEach(col => {
            const tr = document.createElement('tr');
            tr.appendChild(el('td', 'mono', col.name));
            tr.appendChild(el('td', null, col.header || '—'));
            tr.appendChild(el('td', 'muted', (col.samples || []).join(' · ') || '—'));

            const td = document.createElement('td');
            td.appendChild(fieldSelect(col));
            tr.appendChild(td);
            tbody.appendChild(tr);
        });
        table.appendChild(tbody);
        return table;
    }

    function fieldSelect(col) {
        const select = document.createElement('select');
        select.className = 'import-field-select';
        select.setAttribute('aria-label', 'Champ pour la colonne ' + col.name);

        const none = document.createElement('option');
        none.value = IGNORE;
        none.textContent = '— ignorer —';
        select.appendChild(none);

        let group = null;
        let groupName = null;
        (inspection.fields || []).forEach(f => {
            if (f.group !== groupName) {
                groupName = f.group;
                group = document.createElement('optgroup');
                group.label = groupName;
                select.appendChild(group);
            }
            const opt = document.createElement('option');
            opt.value = f.key;
            opt.textContent = f.required ? f.label + ' *' : f.label;
            group.appendChild(opt);
        });

        select.value = assignment.get(col.index) || IGNORE;
        select.addEventListener('change', function () {
            assignment.set(col.index, select.value);
            inspect(toServerMapping()); // l'aperçu est recalculé côté serveur
        });
        return select;
    }

    function previewTable() {
        const details = document.createElement('details');
        details.className = 'import-preview';
        details.open = true;
        details.appendChild(el('summary', null, 'Aperçu des premières lignes'));

        const cols = [
            ['dossard', 'Dossard'], ['nom', 'Nom'], ['prenom', 'Prénom'], ['course', 'Course'],
            ['date_naissance', 'Né(e)'], ['chien_nom', 'Chien'], ['chien_puce', 'Puce'],
            ['chien_date_naissance', 'Chien né le'], ['federation', 'Fédé'], ['licence', 'Licence']
        ];
        const table = el('table', 'data-table import-preview-table');
        const thead = document.createElement('thead');
        thead.appendChild(row('th', cols.map(c => c[1])));
        table.appendChild(thead);

        const tbody = document.createElement('tbody');
        (inspection.preview || []).forEach(item => {
            const tr = document.createElement('tr');
            if (item.error) {
                const td = el('td', 'warn', item.error);
                td.colSpan = cols.length;
                tr.appendChild(td);
                tbody.appendChild(tr);
                return;
            }
            cols.forEach(([key]) => {
                let value = item[key];
                let cls = null;
                if (key === 'dossard' && !value) {
                    value = tempInput.checked ? 'provisoire' : '—';
                    cls = 'muted';
                }
                if (key === 'chien_puce' && value && !item.chien_puce_ok) cls = 'warn';
                tr.appendChild(el('td', cls, value === undefined || value === '' ? '—' : String(value)));
            });
            tbody.appendChild(tr);
        });
        table.appendChild(tbody);
        details.appendChild(table);
        return details;
    }

    tempInput.addEventListener('change', function () {
        if (inspection) render(false);
    });


    // --- Rattachement des dossards provisoires -----------------------------
    // Ne se déclenche que si l'événement porte des inscriptions provisoires et
    // que le fichier apporte de vrais numéros : c'est le passage « numérotation
    // faite ». Le plan est calculé côté serveur, rien n'est écrit avant submit.
    function maybeLoadRenumberPlan() {
        if (!provisoryCount || !inspection || !inspection.with_dossard) {
            resetRenumber();
            return;
        }
        const body = new FormData();
        body.append('file', fileInput.files[0]);
        body.append('mapping', JSON.stringify(toServerMapping()));

        fetch(renumberURL, { method: 'POST', body: body, credentials: 'same-origin' })
            .then(resp => resp.json().then(payload => ({ ok: resp.ok, payload: payload })))
            .then(({ ok, payload }) => {
                if (!ok) {
                    renumberZone.hidden = false;
                    renumberZone.textContent = '';
                    renumberZone.appendChild(el('div', 'flash flash-error',
                        'Rattachement impossible : ' + (payload.error || 'erreur inconnue')));
                    return;
                }
                plan = payload;
                acceptedPairs = new Set((plan.pairs || []).map(p => p.from));
                renderRenumber();
            })
            .catch(err => {
                renumberZone.hidden = false;
                renumberZone.textContent = '';
                renumberZone.appendChild(el('div', 'flash flash-error', err.message));
            });
    }

    function renderRenumber() {
        renumberZone.hidden = false;
        renumberZone.textContent = '';
        if (!plan || !(plan.pairs || []).length) {
            if (plan && plan.provisory) {
                renumberZone.appendChild(el('div', 'flash flash-error',
                    `Aucune des ${plan.provisory} inscription(s) provisoire(s) n'a pu être rattachée. ` +
                    'À l’import, elles seront retirées du rapport et les lignes du fichier créées à neuf.'));
            }
            return;
        }

        const card = el('div', 'import-renumber');
        card.appendChild(el('h3', null, 'Rattachement des dossards provisoires'));
        card.appendChild(el('p', 'muted',
            `${plan.pairs.length} inscription(s) provisoire(s) sur ${plan.provisory} reçoivent leur numéro définitif. ` +
            'Les cases cochées et commentaires du rapport suivent le nouveau numéro. ' +
            'Décocher une ligne la laisse en provisoire : elle sera alors retirée du rapport et recréée sous le nouveau numéro, sans son état.'));

        const actions = el('div', 'import-renumber-actions');
        actions.appendChild(button('Tout cocher', () => { acceptedPairs = new Set(plan.pairs.map(p => p.from)); renderRenumber(); }));
        actions.appendChild(button('Tout décocher', () => { acceptedPairs = new Set(); renderRenumber(); }));
        card.appendChild(actions);

        const table = el('table', 'data-table import-renumber-table');
        const thead = document.createElement('thead');
        thead.appendChild(row('th', ['', 'Provisoire', 'Définitif', 'Nom', 'Prénom', 'Course', 'Chien', 'Rapproché par']));
        table.appendChild(thead);
        const tbody = document.createElement('tbody');
        plan.pairs.forEach(p => {
            const tr = document.createElement('tr');
            const tdCheck = document.createElement('td');
            const cb = document.createElement('input');
            cb.type = 'checkbox';
            cb.checked = acceptedPairs.has(p.from);
            cb.setAttribute('aria-label', `Rattacher le dossard ${p.from} au ${p.to}`);
            cb.addEventListener('change', function () {
                if (cb.checked) acceptedPairs.add(p.from); else acceptedPairs.delete(p.from);
                tr.classList.toggle('row-skipped', !cb.checked);
            });
            tdCheck.appendChild(cb);
            tr.appendChild(tdCheck);
            tr.appendChild(el('td', 'mono', String(p.from)));
            tr.appendChild(el('td', 'mono', String(p.to)));
            tr.appendChild(el('td', null, p.nom || '—'));
            tr.appendChild(el('td', null, p.prenom || '—'));
            tr.appendChild(el('td', null, p.course || '—'));
            tr.appendChild(el('td', null, p.chien_nom || '—'));
            tr.appendChild(el('td', 'muted', p.matched_by === 'identite' ? 'licence / identité' : 'nom + chien'));
            if (!cb.checked) tr.classList.add('row-skipped');
            tbody.appendChild(tr);
        });
        table.appendChild(tbody);
        card.appendChild(table);

        issueList(card, 'Lignes du fichier sans inscription provisoire', plan.unmatched, 'muted');
        issueList(card, 'Inscriptions provisoires absentes du fichier', plan.orphans, 'warn');
        issueList(card, 'Cas à trancher manuellement', plan.conflicts, 'warn');

        renumberZone.appendChild(card);
    }

    function issueList(parent, title, issues, cls) {
        if (!issues || !issues.length) return;
        const details = document.createElement('details');
        details.className = 'import-issues';
        details.appendChild(el('summary', cls, `${title} (${issues.length})`));
        const ul = document.createElement('ul');
        issues.forEach(i => {
            const who = [i.nom, i.prenom].filter(Boolean).join(' ') || '(sans nom)';
            const where = i.dossard ? `dossard ${i.dossard}` : (i.row ? `ligne ${i.row}` : '');
            const what = [i.course, i.chien_nom].filter(Boolean).join(' · ');
            ul.appendChild(el('li', null, `${who} — ${where}${what ? ' — ' + what : ''} : ${i.reason}`));
        });
        details.appendChild(ul);
        parent.appendChild(details);
    }

    function button(label, onClick) {
        const b = document.createElement('button');
        b.type = 'button';
        b.className = 'btn btn-ghost';
        b.textContent = label;
        b.addEventListener('click', onClick);
        return b;
    }

    function labelOf(key) {
        const f = (inspection.fields || []).find(x => x.key === key);
        return f ? f.label : key;
    }

    function columnName(index) {
        let name = '';
        while (index >= 0) {
            name = String.fromCharCode(65 + (index % 26)) + name;
            index = Math.floor(index / 26) - 1;
        }
        return name;
    }

    function el(tag, className, text) {
        const node = document.createElement(tag);
        if (className) node.className = className;
        if (text !== undefined && text !== null) node.textContent = text;
        return node;
    }

    function row(tag, values) {
        const tr = document.createElement('tr');
        values.forEach(v => tr.appendChild(el(tag, null, v)));
        return tr;
    }
})();
