// Wrapper WebSocket avec reconnexion exponentielle + callbacks par type de message.
// Usage :
//   const ws = Canivet.connectWS('/ws/events/' + eventId, {
//     onStatus: (state) => {...},          // state: 'open' | 'closed' | 'reconnecting'
//     onMessage: (type, payload) => {...},
//   });
(function () {
    'use strict';
    window.Canivet = window.Canivet || {};

    function connectWS(path, opts) {
        opts = opts || {};
        let ws = null;
        let closedByUser = false;
        let retry = 0;
        const maxDelay = 30000;

        const scheme = location.protocol === 'https:' ? 'wss' : 'ws';
        const url = scheme + '://' + location.host + path;

        function fire(state) {
            if (opts.onStatus) opts.onStatus(state);
        }

        function open() {
            fire(retry === 0 ? 'opening' : 'reconnecting');
            ws = new WebSocket(url);
            ws.addEventListener('open', () => {
                retry = 0;
                fire('open');
            });
            ws.addEventListener('message', (ev) => {
                let msg;
                try { msg = JSON.parse(ev.data); } catch { return; }
                if (!msg || !msg.type) return;
                if (opts.onMessage) opts.onMessage(msg.type, msg.payload);
            });
            ws.addEventListener('close', () => {
                if (closedByUser) return;
                fire('closed');
                retry++;
                const delay = Math.min(maxDelay, 1000 * Math.pow(2, retry - 1));
                setTimeout(open, delay);
            });
            ws.addEventListener('error', () => {
                try { ws.close(); } catch {}
            });
        }

        open();

        return {
            send(obj) {
                if (ws && ws.readyState === WebSocket.OPEN) {
                    ws.send(JSON.stringify(obj));
                }
            },
            close() {
                closedByUser = true;
                if (ws) ws.close();
            },
        };
    }

    window.Canivet.connectWS = connectWS;
})();
