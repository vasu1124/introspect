    (() => {
        let ws = null;
        let reconnectTimer = null;
        let eventCount = window.DYNCONFIG.eventCount;
        let currentRawYaml = window.DYNCONFIG.rawYaml;

    // DOM Elements
    const wsStatusBadge = document.getElementById('wsStatusBadge');
    const wsStatusDot = document.getElementById('wsStatusDot');
    const wsStatusText = document.getElementById('wsStatusText');
    const alertBanner = document.getElementById('alertBanner');
    const yamlEditor = document.getElementById('yamlEditor');
    const applyConfigBtn = document.getElementById('applyConfigBtn');
    const applySpinner = document.getElementById('applySpinner');
    const applyIcon = document.getElementById('applyIcon');
    const resetEditorBtn = document.getElementById('resetEditorBtn');
    const editorStatus = document.getElementById('editorStatus');
    const tabYamlBtn = document.getElementById('tabYamlBtn');
    const tabJsonBtn = document.getElementById('tabJsonBtn');
    const yamlViewContainer = document.getElementById('yamlViewContainer');
    const jsonViewContainer = document.getElementById('jsonViewContainer');
    const rawYamlContent = document.getElementById('rawYamlContent');
    const parsedJsonContent = document.getElementById('parsedJsonContent');
    const currentStateCard = document.getElementById('currentStateCard');
    const updateFlashBadge = document.getElementById('updateFlashBadge');
    const lastUpdatedTime = document.getElementById('lastUpdatedTime');
    const eventLogContainer = document.getElementById('eventLogContainer');
    const eventCountBadge = document.getElementById('eventCountBadge');
    const clearLogBtn = document.getElementById('clearLogBtn');
    const emptyLogPlaceholder = document.getElementById('emptyLogPlaceholder');

    // Tab switching
    tabYamlBtn.addEventListener('click', () => {
        tabYamlBtn.classList.remove('text-gray-400');
        tabYamlBtn.classList.add('bg-purple-600', 'text-white');
        tabJsonBtn.classList.remove('bg-purple-600', 'text-white');
        tabJsonBtn.classList.add('text-gray-400');
        yamlViewContainer.classList.remove('hidden');
        jsonViewContainer.classList.add('hidden');
    });

    tabJsonBtn.addEventListener('click', () => {
        tabJsonBtn.classList.remove('text-gray-400');
        tabJsonBtn.classList.add('bg-purple-600', 'text-white');
        tabYamlBtn.classList.remove('bg-purple-600', 'text-white');
        tabYamlBtn.classList.add('text-gray-400');
        jsonViewContainer.classList.remove('hidden');
        yamlViewContainer.classList.add('hidden');
    });

    // Reset button
    resetEditorBtn.addEventListener('click', () => {
        yamlEditor.value = currentRawYaml;
        editorStatus.textContent = "Reset to current state";
        setTimeout(() => { editorStatus.textContent = "Ready to edit"; }, 2000);
    });

    // Clear log button
    clearLogBtn.addEventListener('click', () => {
        eventLogContainer.innerHTML = '<div id="emptyLogPlaceholder" class="text-center py-6 text-gray-500">Log cleared. Waiting for new events...</div>';
        eventCount = 0;
        eventCountBadge.textContent = "0 events";
    });

    // Helper: Show banner alert
    function showAlert(type, message) {
        alertBanner.className = `rounded-xl p-4 transition-all duration-300 border flex items-center justify-between ${type === 'success' ? 'bg-emerald-500/10 text-emerald-300 border-emerald-500/30' :
                type === 'error' ? 'bg-rose-500/10 text-rose-300 border-rose-500/30' :
                    'bg-purple-500/10 text-purple-300 border-purple-500/30'
            }`;
        alertBanner.innerHTML = `
            <div class="flex items-center space-x-3">
                <svg class="w-5 h-5 flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    ${type === 'success'
                ? '<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 13l4 4L19 7"></path>'
                : '<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 8v4m0 4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z"></path>'}
                </svg>
                <span class="text-sm font-medium">${message}</span>
            </div>
            <button type="button" onclick="document.getElementById('alertBanner').classList.add('hidden')" class="text-gray-400 hover:text-white text-xs px-2 py-1">Dismiss</button>
        `;
        alertBanner.classList.remove('hidden');
    }

    // Apply to Cluster via POST /dynconfig/apply
    applyConfigBtn.addEventListener('click', async () => {
        const content = yamlEditor.value.trim();
        if (!content) {
            showAlert('error', 'Editor content cannot be empty.');
            return;
        }

        applyConfigBtn.disabled = true;
        applySpinner.classList.remove('hidden');
        applyIcon.classList.add('hidden');
        editorStatus.textContent = "Applying to cluster...";

        try {
            const resp = await fetch('/dynconfig/apply', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ content: content })
            });

            const data = await resp.json();
            if (resp.ok && data.success) {
                showAlert('success', data.message);
                editorStatus.textContent = "Applied successfully!";
            } else {
                showAlert('error', data.error || 'Failed to apply configuration.');
                editorStatus.textContent = "Apply failed";
            }
        } catch (err) {
            showAlert('error', `Network error: ${err.message}`);
            editorStatus.textContent = "Network error";
        } finally {
            applyConfigBtn.disabled = false;
            applySpinner.classList.add('hidden');
            applyIcon.classList.remove('hidden');
            setTimeout(() => { editorStatus.textContent = "Ready to edit"; }, 3000);
        }
    });

    // Helper: Append event to log
    function appendEventLog(event) {
        if (!event) return;
        const emptyPl = document.getElementById('emptyLogPlaceholder');
        if (emptyPl) emptyPl.remove();

        const op = event.op || 'WRITE';
        let opClass = 'bg-purple-500/20 text-purple-300 border-purple-500/30';
        if (op === 'WRITE') opClass = 'bg-emerald-500/20 text-emerald-300 border-emerald-500/30';
        else if (op === 'CREATE') opClass = 'bg-blue-500/20 text-blue-300 border-blue-500/30';
        else if (op === 'RENAME') opClass = 'bg-amber-500/20 text-amber-300 border-amber-500/30';
        else if (op === 'REMOVE') opClass = 'bg-rose-500/20 text-rose-300 border-rose-500/30';

        const row = document.createElement('div');
        row.className = 'flex items-center justify-between p-2 rounded-lg bg-gray-900/50 border border-gray-800/60 hover:bg-gray-850/60 transition-colors animate-pulse';
        row.innerHTML = `
            <div class="flex items-center space-x-3">
                <span class="px-2 py-0.5 rounded font-bold text-[10px] ${opClass}">${op}</span>
                <span class="text-gray-300">${event.file || 'example.yaml'}</span>
                <span class="text-gray-500 text-[11px]">— ${event.message || ''}</span>
            </div>
            <span class="text-gray-500">${event.timestamp || new Date().toLocaleTimeString()}</span>
        `;

        eventLogContainer.insertBefore(row, eventLogContainer.firstChild);
        setTimeout(() => row.classList.remove('animate-pulse'), 1000);

        eventCount++;
        eventCountBadge.textContent = `${eventCount} events`;
    }

    // Helper: Update visible current state
    function updateCurrentState(rawContent, configJson) {
        if (rawContent !== undefined && rawContent !== null) {
            currentRawYaml = rawContent;
            rawYamlContent.querySelector('code').textContent = rawContent;
        }
        if (configJson !== undefined && configJson !== null) {
            parsedJsonContent.querySelector('code').textContent = configJson;
        }

        lastUpdatedTime.textContent = `Last sync: ${new Date().toLocaleTimeString()}`;

        // Flash visual highlight
        currentStateCard.classList.add('border-emerald-500', 'bg-emerald-500/5');
        updateFlashBadge.classList.remove('hidden');

        setTimeout(() => {
            currentStateCard.classList.remove('border-emerald-500', 'bg-emerald-500/5');
            updateFlashBadge.classList.add('hidden');
        }, 2000);
    }

    // Connect WebSocket
    function connectWebSocket() {
        if (ws) {
            try { ws.close(); } catch (e) { }
        }

        let wsUrl = window.location.href.replace(/^http/, 'ws');
        wsUrl = wsUrl.replace(/\/dynconfig(\/.*)?$/, '/dynconfigws');

        wsStatusBadge.className = 'inline-flex items-center px-3 py-1 rounded-full text-xs font-medium bg-amber-500/20 text-amber-300 border border-amber-500/30';
        wsStatusDot.className = 'w-2 h-2 mr-2 rounded-full bg-amber-400 animate-pulse';
        wsStatusText.textContent = 'Connecting...';

        ws = new WebSocket(wsUrl);

        ws.onopen = () => {
            wsStatusBadge.className = 'inline-flex items-center px-3 py-1 rounded-full text-xs font-medium bg-emerald-500/20 text-emerald-300 border border-emerald-500/30';
            wsStatusDot.className = 'w-2 h-2 mr-2 rounded-full bg-emerald-400';
            wsStatusText.textContent = 'Live Connected';
            if (reconnectTimer) {
                clearTimeout(reconnectTimer);
                reconnectTimer = null;
            }
        };

        ws.onmessage = (evt) => {
            try {
                const msg = JSON.parse(evt.data);
                if (msg.type === 'init') {
                    updateCurrentState(msg.rawContent, msg.configJson);
                    if (msg.events && msg.events.length > 0) {
                        eventLogContainer.innerHTML = '';
                        eventCount = 0;
                        msg.events.forEach(e => appendEventLog(e));
                    }
                } else if (msg.type === 'fsnotify') {
                    appendEventLog(msg.event);
                    updateCurrentState(msg.rawContent, msg.configJson);
                    showAlert('success', `fsnotify ${msg.event ? msg.event.op : 'UPDATE'}: Configuration reloaded from ${msg.event ? msg.event.file : 'volume'}`);
                }
            } catch (err) {
                console.error('[dynconfigws] parse error:', err);
            }
        };

        ws.onclose = () => {
            wsStatusBadge.className = 'inline-flex items-center px-3 py-1 rounded-full text-xs font-medium bg-rose-500/20 text-rose-300 border border-rose-500/30';
            wsStatusDot.className = 'w-2 h-2 mr-2 rounded-full bg-rose-400';
            wsStatusText.textContent = 'Disconnected';
            reconnectTimer = setTimeout(connectWebSocket, 3000);
        };

        ws.onerror = (err) => {
            console.error('[dynconfigws] error:', err);
        };
    }

    // Initialize WebSocket on page load
    connectWebSocket();
}) ();
