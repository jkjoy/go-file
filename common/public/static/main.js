(function () {
    'use strict';

    const EXT_FAMILIES = {
        zip: 'archive', rar: 'archive', '7z': 'archive', tar: 'archive', gz: 'archive', bz2: 'archive', xz: 'archive', dmg: 'archive', iso: 'archive',
        png: 'image', jpg: 'image', jpeg: 'image', gif: 'image', webp: 'image', svg: 'image', bmp: 'image', ico: 'image', avif: 'image', heic: 'image',
        mp4: 'video', webm: 'video', ogv: 'video', mov: 'video', mkv: 'video', avi: 'video', m4v: 'video',
        mp3: 'audio', wav: 'audio', ogg: 'audio', flac: 'audio', m4a: 'audio', aac: 'audio',
        pdf: 'doc', doc: 'doc', docx: 'doc', ppt: 'doc', pptx: 'doc', xls: 'doc', xlsx: 'doc', txt: 'doc', md: 'doc', epub: 'doc', csv: 'doc',
        js: 'code', ts: 'code', jsx: 'code', tsx: 'code', go: 'code', py: 'code', html: 'code', css: 'code', json: 'code', java: 'code',
        c: 'code', cpp: 'code', h: 'code', sh: 'code', php: 'code', rb: 'code', rs: 'code', sql: 'code', yml: 'code', yaml: 'code', xml: 'code', toml: 'code', ini: 'code', conf: 'code', log: 'code'
    };

    const PREVIEW_AUDIO = new Set(['mp3', 'wav', 'ogg', 'm4a', 'flac', 'aac']);
    const PREVIEW_VIDEO = new Set(['mp4', 'webm', 'ogv', 'mov']);
    const PREVIEW_IMAGE = new Set(['png', 'jpg', 'jpeg', 'gif', 'webp', 'svg', 'bmp', 'ico', 'avif']);
    const PREVIEW_TEXT = new Set([
        'txt', 'md', 'json', 'yml', 'yaml', 'xml', 'csv', 'log', 'sh', 'go', 'js', 'ts',
        'jsx', 'tsx', 'py', 'html', 'css', 'sql', 'ini', 'conf', 'toml', 'c', 'cpp', 'h',
        'java', 'rs', 'rb', 'php'
    ]);
    const MAX_TEXT_PREVIEW_BYTES = 512 * 1024;

    let toastTimer = null;
    let messageTimer = null;
    let activeUploadXhr = null;
    let qriousPromise = null;
    let confirmResolver = null;
    let fallbackCopyArea = null;

    function $(id) {
        return document.getElementById(id);
    }

    function formatBytes(bytes) {
        if (!Number.isFinite(bytes) || bytes < 0) return '0 B';
        if (bytes < 1024) return `${bytes} B`;
        const units = ['KB', 'MB', 'GB', 'TB'];
        let value = bytes / 1024;
        let idx = 0;
        while (value >= 1024 && idx < units.length - 1) {
            value /= 1024;
            idx += 1;
        }
        return `${value.toFixed(value >= 100 ? 0 : value >= 10 ? 1 : 2)} ${units[idx]}`;
    }

    function getPathParam() {
        const params = new URLSearchParams(window.location.search);
        const path = params.get('path');
        return path && path.trim() !== '' ? path : '/';
    }

    function isExplorerPage() {
        return window.location.pathname.startsWith('/explorer');
    }

    function getFileExt(nameOrLink) {
        const clean = String(nameOrLink || '').split('?')[0].split('#')[0];
        const base = clean.split('/').pop() || '';
        const dotIdx = base.lastIndexOf('.');
        if (dotIdx <= 0 || dotIdx === base.length - 1) return '';
        return base.slice(dotIdx + 1).toLowerCase();
    }

    function getFilename(link) {
        const clean = String(link || '').split('?')[0].split('#')[0];
        const raw = clean.split('/').pop() || clean;
        try {
            return decodeURIComponent(raw);
        } catch (_) {
            return raw;
        }
    }

    function isMobile() {
        return window.innerWidth <= 768;
    }

    /* ---------- Toast & Banner ---------- */
    function showToast(message, type = 'success', timeout = 2800) {
        const toast = $('toast');
        if (!toast) return;
        clearTimeout(toastTimer);
        toast.textContent = message;
        toast.className = `is-${type} is-visible`;
        toastTimer = setTimeout(() => {
            toast.classList.remove('is-visible');
        }, timeout);
    }

    function showMessage(message, isError = false) {
        const banner = $('messageToast');
        const text = $('messageToastText');
        if (!banner || !text) {
            showToast(message, isError ? 'danger' : 'info');
            return;
        }
        clearTimeout(messageTimer);
        text.textContent = message;
        banner.className = isError ? 'alert is-danger' : 'alert';
        if (isError) {
            const nav = $('nav');
            if (nav) nav.scrollIntoView({ behavior: 'smooth', block: 'start' });
        }
        messageTimer = setTimeout(() => {
            banner.classList.add('is-hidden');
        }, isError ? 5000 : 2500);
    }

    /* ---------- Clipboard ---------- */
    async function copyText(text) {
        const str = String(text ?? '');
        if (navigator.clipboard && window.isSecureContext) {
            try {
                await navigator.clipboard.writeText(str);
                return true;
            } catch (_) {
                // Fall through to execCommand fallback
            }
        }
        if (!fallbackCopyArea) {
            fallbackCopyArea = document.createElement('textarea');
            fallbackCopyArea.setAttribute('readonly', '');
            fallbackCopyArea.setAttribute('aria-hidden', 'true');
            fallbackCopyArea.style.cssText = 'position:fixed;top:-9999px;left:-9999px;opacity:0;pointer-events:none;';
            document.body.appendChild(fallbackCopyArea);
        }
        fallbackCopyArea.value = str;
        fallbackCopyArea.select();
        fallbackCopyArea.setSelectionRange(0, str.length);
        try {
            return document.execCommand('copy');
        } catch (_) {
            return false;
        }
    }

    async function copyLink(link) {
        const url = new URL(link, window.location.origin).href;
        let displayUrl = url;
        try {
            displayUrl = decodeURI(url);
        } catch (_) {
            // keep encoded url
        }
        const ok = await copyText(displayUrl);
        if (ok) {
            showToast(`已复制：${displayUrl}`, 'success');
        } else {
            showToast('复制失败，请手动复制链接', 'danger');
        }
    }

    /* ---------- Modals ---------- */
    function syncBodyScrollLock() {
        const anyActive = document.querySelector('.modal.is-active') !== null;
        document.body.classList.toggle('modal-open', anyActive);
    }

    function showModal(id) {
        const modal = $(id);
        if (!modal) return;
        modal.classList.add('is-active');
        modal.setAttribute('aria-hidden', 'false');
        syncBodyScrollLock();
    }

    function closeModal(id) {
        const modal = $(id);
        if (!modal) return;
        modal.classList.remove('is-active');
        modal.setAttribute('aria-hidden', 'true');

        if (id === 'displayModal') {
            const content = $('displayModalContent');
            if (content) content.replaceChildren();
        }
        if (id === 'confirmModal' && confirmResolver) {
            const resolve = confirmResolver;
            confirmResolver = null;
            resolve(false);
        }
        syncBodyScrollLock();
    }

    function closeTopModal() {
        const modals = document.querySelectorAll('.modal.is-active');
        if (modals.length === 0) return false;
        closeModal(modals[modals.length - 1].id);
        return true;
    }

    function confirmAction(options) {
        const modal = $('confirmModal');
        if (!modal) {
            return Promise.resolve(window.confirm(options.message || '确定继续此操作吗？'));
        }
        const titleEl = $('confirmModalTitle');
        const msgEl = $('confirmModalMessage');
        const okBtn = $('confirmModalOk');
        if (titleEl) titleEl.textContent = options.title || '确认操作';
        if (msgEl) msgEl.textContent = options.message || '此操作不可撤销，确定要继续吗？';
        if (okBtn) {
            okBtn.textContent = options.confirmText || '确认';
            okBtn.className = options.danger ? 'btn btn-danger-solid' : 'btn btn-primary';
        }
        showModal('confirmModal');
        return new Promise((resolve) => {
            confirmResolver = resolve;
        });
    }

    /* ---------- Upload Modal & XHR Upload ---------- */
    function renderSelectedFiles(files) {
        const listEl = $('selectedFilesList');
        const titleEl = $('uploadFileDialogTitle');
        if (listEl) {
            listEl.replaceChildren();
            Array.from(files || []).forEach((file) => {
                const chip = document.createElement('span');
                chip.className = 'selected-file-chip';
                const nameSpan = document.createElement('span');
                nameSpan.textContent = file.name;
                nameSpan.title = file.name;
                const sizeSmall = document.createElement('small');
                sizeSmall.textContent = formatBytes(file.size);
                chip.append(nameSpan, sizeSmall);
                listEl.appendChild(chip);
            });
        }
        if (!titleEl) return;
        if (!files || files.length === 0) {
            titleEl.textContent = isExplorerPage()
                ? `上传文件到 "${getPathParam()}"`
                : '上传文件或创建文本分享';
        } else if (files.length === 1) {
            titleEl.textContent = `已选择：${files[0].name}`;
        } else {
            titleEl.textContent = `已选择 ${files.length} 个文件`;
        }
    }

    function showUploadModal() {
        const input = $('fileInput');
        renderSelectedFiles(input ? input.files : null);
        showModal('uploadModal');
    }

    function extractXhrErrorMessage(xhr) {
        const text = (xhr.responseText || '').trim();
        if (text) {
            try {
                const parsed = JSON.parse(text);
                if (parsed && typeof parsed.message === 'string' && parsed.message.trim()) {
                    return parsed.message.trim();
                }
            } catch (_) {
                // Ignore JSON parse errors for non-JSON responses
            }
            if (!text.startsWith('<')) {
                return text.slice(0, 120);
            }
        }
        if (xhr.status === 413) {
            return '文件过大，超出服务器上传限制 (HTTP 413)';
        }
        return `HTTP ${xhr.status}`;
    }

    function uploadFile() {
        const input = $('fileInput');
        const descEl = $('fileUploadDescription');
        const files = input ? input.files : [];
        const description = descEl ? descEl.value : '';
        if ((!files || files.length === 0) && description.trim() === '') {
            showToast('请选择文件或输入文本描述内容', 'danger');
            return;
        }

        closeModal('uploadModal');

        const card = $('fileUploadCard');
        const titleEl = $('fileUploadTitle');
        const progressEl = $('fileUploadProgress');
        const detailEl = $('fileUploadDetail');
        const cancelBtn = $('cancelUploadBtn');

        if (card) card.classList.remove('is-hidden');
        if (progressEl) progressEl.value = 0;
        if (cancelBtn) cancelBtn.hidden = false;
        if (titleEl) {
            titleEl.textContent = files.length > 0
                ? `正在上传 ${files.length} 个文件...`
                : '正在创建文本分享...';
        }
        if (detailEl) detailEl.textContent = '准备传输...';

        const formData = new FormData();
        for (let i = 0; i < files.length; i++) {
            formData.append('file', files[i]);
        }
        formData.append('description', description);
        formData.append('path', isExplorerPage() ? getPathParam() : '');

        if (activeUploadXhr) {
            activeUploadXhr.abort();
        }

        const xhr = new XMLHttpRequest();
        activeUploadXhr = xhr;

        xhr.upload.addEventListener('progress', (ev) => {
            if (!ev.lengthComputable) return;
            const percent = Math.round((ev.loaded / ev.total) * 100);
            if (progressEl) progressEl.value = percent;
            if (detailEl) {
                detailEl.textContent = `${percent}% · ${formatBytes(ev.loaded)} / ${formatBytes(ev.total)}`;
            }
        });

        xhr.addEventListener('load', () => {
            activeUploadXhr = null;
            if (cancelBtn) cancelBtn.hidden = true;
            if (xhr.status === 403) {
                const msg = extractXhrErrorMessage(xhr);
                if (titleEl) titleEl.textContent = '上传权限不足';
                if (detailEl) detailEl.textContent = msg;
                showToast(msg || '权限不足，请先登录', 'danger');
                if (!document.querySelector('.nav-user')) {
                    setTimeout(() => { window.location.href = '/login'; }, 800);
                }
                return;
            }
            if (xhr.status >= 200 && xhr.status < 400) {
                if (progressEl) progressEl.value = 100;
                if (titleEl) titleEl.textContent = '上传完成，正在刷新...';
                window.location.reload();
            } else {
                const msg = extractXhrErrorMessage(xhr);
                if (titleEl) titleEl.textContent = '文件上传失败';
                if (detailEl) detailEl.textContent = msg;
                showToast(`上传失败：${msg}`, 'danger');
            }
        });

        xhr.addEventListener('error', () => {
            activeUploadXhr = null;
            if (cancelBtn) cancelBtn.hidden = true;
            if (titleEl) titleEl.textContent = '文件上传失败';
            if (detailEl) detailEl.textContent = '网络连接中断或服务不可用';
            showToast('文件上传失败，请检查网络连接', 'danger');
        });

        xhr.addEventListener('abort', () => {
            activeUploadXhr = null;
            if (cancelBtn) cancelBtn.hidden = true;
            if (titleEl) titleEl.textContent = '上传已取消';
            if (detailEl) detailEl.textContent = '您可以重新发起上传';
            showToast('已取消上传', 'info');
        });

        xhr.open('POST', '/api/file');
        xhr.send(formData);
    }

    function cancelUpload() {
        if (activeUploadXhr) {
            activeUploadXhr.abort();
        }
    }

    /* ---------- File Operations ---------- */
    async function deleteFile(id, link, filename) {
        const displayName = filename || getFilename(link);
        const confirmed = await confirmAction({
            title: '删除文件',
            message: `确定要删除「${displayName}」吗？此操作不可恢复。`,
            confirmText: '确认删除',
            danger: true
        });
        if (!confirmed) return;

        try {
            const res = await fetch('/api/file', {
                method: 'DELETE',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ id: Number(id), link })
            });
            const data = await res.json();
            if (!res.ok || !data.success) {
                showMessage(data.message || '删除失败', true);
                return;
            }
            const card = $(`file-${id}`);
            if (card) card.remove();
            showToast(`已删除：${displayName}`, 'success');
        } catch (err) {
            showMessage(`删除请求失败：${err.message}`, true);
        }
    }

    function updateDownloadCounter(id) {
        const el = $(id);
        if (!el) return;
        const match = el.textContent.match(/\d+/);
        const current = match ? parseInt(match[0], 10) : 0;
        el.textContent = `${current + 1} 次下载`;
    }

    /* ---------- QR Code (Lazy Load) ---------- */
    function ensureQRious() {
        if (typeof window.QRious === 'function') {
            return Promise.resolve(window.QRious);
        }
        if (qriousPromise) return qriousPromise;
        qriousPromise = new Promise((resolve, reject) => {
            const script = document.createElement('script');
            script.src = '/public/lib/qrious.min.js';
            script.async = true;
            script.onload = () => resolve(window.QRious);
            script.onerror = () => {
                qriousPromise = null;
                reject(new Error('二维码组件加载失败'));
            };
            document.head.appendChild(script);
        });
        return qriousPromise;
    }

    async function showQRCode(link) {
        const url = new URL(link, window.location.origin).href;
        try {
            const QRiousCtor = await ensureQRious();
            const canvas = $('qrcode');
            if (canvas) {
                new QRiousCtor({
                    element: canvas,
                    value: url,
                    size: 200,
                    background: '#ffffff',
                    foreground: '#172136'
                });
            }
            const qrUrl = $('qrUrlText');
            if (qrUrl) {
                try {
                    qrUrl.textContent = decodeURI(url);
                } catch (_) {
                    qrUrl.textContent = url;
                }
            }
            showModal('qrcodeModal');
        } catch (err) {
            showToast(err.message, 'danger');
        }
    }

    /* ---------- Safe File Preview ---------- */
    async function displayFile(link, explicitName) {
        const filename = explicitName || getFilename(link);
        const ext = getFileExt(filename) || getFileExt(link);
        const titleEl = $('displayModalTitle');
        const contentEl = $('displayModalContent');
        const openLinkEl = $('displayModalOpenLink');
        const dlLinkEl = $('displayModalDownloadLink');

        if (!contentEl) {
            window.open(link, '_blank', 'noopener');
            return;
        }

        if (titleEl) titleEl.textContent = filename;
        if (openLinkEl) openLinkEl.href = link;
        if (dlLinkEl) {
            dlLinkEl.href = link;
            dlLinkEl.setAttribute('download', filename);
        }

        contentEl.replaceChildren();

        if (PREVIEW_AUDIO.has(ext)) {
            const audio = document.createElement('audio');
            audio.controls = true;
            audio.src = link;
            contentEl.appendChild(audio);
            showModal('displayModal');
            return;
        }

        if (PREVIEW_VIDEO.has(ext)) {
            const video = document.createElement('video');
            video.controls = true;
            video.playsInline = true;
            video.src = link;
            contentEl.appendChild(video);
            showModal('displayModal');
            return;
        }

        if (PREVIEW_IMAGE.has(ext)) {
            const img = document.createElement('img');
            img.src = link;
            img.alt = filename;
            contentEl.appendChild(img);
            showModal('displayModal');
            return;
        }

        if (ext === 'pdf') {
            if (isMobile()) {
                window.open(link, '_blank', 'noopener');
                return;
            }
            const iframe = document.createElement('iframe');
            iframe.src = link;
            iframe.title = filename;
            contentEl.appendChild(iframe);
            showModal('displayModal');
            return;
        }

        if (PREVIEW_TEXT.has(ext)) {
            const loading = document.createElement('p');
            loading.className = 'muted';
            loading.textContent = '正在加载文本预览...';
            contentEl.appendChild(loading);
            showModal('displayModal');
            try {
                const res = await fetch(link);
                if (!res.ok) throw new Error(`HTTP ${res.status}`);
                const contentLength = Number(res.headers.get('content-length') || 0);
                if (contentLength > MAX_TEXT_PREVIEW_BYTES) {
                    loading.textContent = `文件较大（${formatBytes(contentLength)}），请点击下方按钮直接打开或下载查看。`;
                    return;
                }
                const text = await res.text();
                contentEl.replaceChildren();
                const pre = document.createElement('pre');
                pre.className = 'preview-code';
                const code = document.createElement('code');
                code.textContent = text.length > MAX_TEXT_PREVIEW_BYTES
                    ? `${text.slice(0, MAX_TEXT_PREVIEW_BYTES)}\n\n... (内容过长已截断，请下载查看完整文件)`
                    : text;
                pre.appendChild(code);
                contentEl.appendChild(pre);
            } catch (err) {
                loading.textContent = `预览加载失败：${err.message}`;
            }
            return;
        }

        window.open(link, '_blank', 'noopener');
    }

    /* ---------- Image Host ---------- */
    function createImageResultCard(filename) {
        const url = new URL('/image/' + encodeURIComponent(filename), window.location.origin).href;
        const markdown = `![${filename}](${url})`;
        const htmlTag = `<img src="${url}" alt="${filename}">`;

        const card = document.createElement('div');
        card.className = 'image-result-card';

        const thumbLink = document.createElement('a');
        thumbLink.className = 'image-thumb-link';
        thumbLink.href = url;
        thumbLink.target = '_blank';
        thumbLink.rel = 'noopener';
        thumbLink.title = '在新窗口查看原图';

        const thumbImg = document.createElement('img');
        thumbImg.src = url;
        thumbImg.alt = filename;
        thumbImg.loading = 'lazy';
        thumbLink.appendChild(thumbImg);

        const body = document.createElement('div');
        body.className = 'image-result-body';

        const input = document.createElement('input');
        input.className = 'input is-mono';
        input.type = 'text';
        input.readOnly = true;
        input.value = url;
        input.addEventListener('click', () => input.select());

        const actions = document.createElement('div');
        actions.className = 'image-result-actions';

        const makeCopyBtn = (label, content) => {
            const btn = document.createElement('button');
            btn.type = 'button';
            btn.className = 'btn btn-outline btn-sm';
            btn.textContent = label;
            btn.addEventListener('click', async () => {
                const ok = await copyText(content);
                showToast(ok ? `已复制${label}` : '复制失败', ok ? 'success' : 'danger');
            });
            return btn;
        };

        actions.append(
            makeCopyBtn('直链', url),
            makeCopyBtn('Markdown', markdown),
            makeCopyBtn('HTML', htmlTag)
        );

        body.append(input, actions);
        card.append(thumbLink, body);
        return card;
    }

    function uploadImages(fileList) {
        const files = Array.from(fileList || []);
        const imageFiles = files.filter((f) => f.type && f.type.startsWith('image/'));
        if (imageFiles.length === 0) {
            showToast('请选择有效的图片文件（PNG/JPG/GIF/WebP 等）', 'danger');
            return;
        }
        if (imageFiles.length < files.length) {
            showToast(`已跳过 ${files.length - imageFiles.length} 个非图片文件`, 'info');
        }

        const box = $('promptBox');
        const progressEl = $('imageUploadProgress');
        const statusEl = $('imageUploadStatus');
        const panelEl = $('imageUploadPanel');
        if (box) box.classList.remove('is-hidden');
        if (progressEl) progressEl.value = 0;
        if (statusEl) statusEl.textContent = `正在上传 ${imageFiles.length} 张图片...`;

        const formData = new FormData();
        imageFiles.forEach((f) => formData.append('image', f));

        const xhr = new XMLHttpRequest();
        xhr.upload.addEventListener('progress', (ev) => {
            if (!ev.lengthComputable || !progressEl) return;
            progressEl.value = Math.round((ev.loaded / ev.total) * 100);
        });

        xhr.addEventListener('load', () => {
            if (xhr.status === 403) {
                const msg = extractXhrErrorMessage(xhr);
                if (statusEl) statusEl.textContent = msg || '无上传权限';
                showToast(msg || '无上传权限，请先登录', 'danger');
                if (!document.querySelector('.nav-user')) {
                    setTimeout(() => { window.location.href = '/login'; }, 800);
                }
                return;
            }
            let res;
            try {
                res = JSON.parse(xhr.responseText);
            } catch (_) {
                const msg = extractXhrErrorMessage(xhr);
                if (statusEl) statusEl.textContent = `上传失败：${msg}`;
                showToast(`图片上传失败：${msg}`, 'danger');
                return;
            }
            if (xhr.status === 200 && res.success) {
                if (progressEl) progressEl.value = 100;
                const filenames = Array.isArray(res.data) ? res.data : [];
                if (statusEl) statusEl.textContent = `成功上传 ${filenames.length} 张图片`;
                if (panelEl) {
                    filenames.forEach((name) => {
                        panelEl.prepend(createImageResultCard(name));
                    });
                }
                showToast(`已上传 ${filenames.length} 张图片`, 'success');
            } else {
                const msg = res.message || `HTTP ${xhr.status}`;
                if (statusEl) statusEl.textContent = `上传失败：${msg}`;
                showToast(`上传失败：${msg}`, 'danger');
            }
        });

        xhr.addEventListener('error', () => {
            if (statusEl) statusEl.textContent = '图片上传失败：网络错误';
            showToast('图片上传失败', 'danger');
        });

        xhr.open('POST', '/api/image');
        xhr.send(formData);
    }

    async function deleteImage() {
        const input = $('inputDeleteImage');
        if (!input || input.value.trim() === '') {
            showToast('请输入待删除图片的 URL 或文件名', 'danger');
            return;
        }
        const raw = input.value.trim().split('?')[0].split('#')[0];
        const parts = raw.split('/');
        const filename = decodeURIComponent(parts[parts.length - 1] || '');
        if (!filename) {
            showToast('无法解析图片文件名', 'danger');
            return;
        }

        const confirmed = await confirmAction({
            title: '删除图片',
            message: `确定要删除图片「${filename}」吗？`,
            confirmText: '确认删除',
            danger: true
        });
        if (!confirmed) return;

        try {
            const res = await fetch('/api/image', {
                method: 'DELETE',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ filename })
            });
            const data = await res.json();
            if (data.success) {
                input.value = '';
                showToast('图片已成功删除', 'success');
            } else {
                showToast(data.message || '删除失败', 'danger');
            }
        } catch (err) {
            showToast(`删除失败：${err.message}`, 'danger');
        }
    }

    /* ---------- Admin / Account API Helpers ---------- */
    async function updateOption(key, inputElementId, originValue = '') {
        const el = $(inputElementId);
        if (!el) return false;
        const value = el.value;
        try {
            const response = await fetch('/api/option', {
                method: 'PUT',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ key, value })
            });
            const result = await response.json();
            if (!response.ok || !result.success) {
                throw new Error(result.message || '请稍后重试');
            }
            showToast('配置已更新', 'success');
            return true;
        } catch (err) {
            showToast(`更新失败：${err.message}`, 'danger');
            if (originValue !== '') el.value = originValue;
            return false;
        }
    }

    async function updateUser(key, inputElementId) {
        const el = $(inputElementId);
        if (!el) return;
        const value = el.value.trim();
        if (value === '') {
            showToast('输入内容不能为空', 'danger');
            return;
        }
        try {
            const response = await fetch('/api/user', {
                method: 'PUT',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ [key]: value })
            });
            const result = await response.json();
            if (result.success) {
                el.value = '';
                showToast('账户信息已更新', 'success');
            } else {
                showToast(`更新失败：${result.message}`, 'danger');
            }
        } catch (err) {
            showToast(`请求失败：${err.message}`, 'danger');
        }
    }

    async function createUser() {
        const usernameEl = $('newUserName');
        const passwordEl = $('newUserPassword');
        const typeEl = $('newUserType');
        const username = usernameEl ? usernameEl.value.trim() : '';
        const password = passwordEl ? passwordEl.value : '';
        const type = typeEl ? typeEl.value : '1';
        if (!username || !password) {
            showToast('请填写用户名和密码', 'danger');
            return;
        }
        try {
            const response = await fetch('/api/user', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ username, password, type })
            });
            const result = await response.json();
            if (result.success) {
                usernameEl.value = '';
                passwordEl.value = '';
                showToast(`已添加用户：${username}`, 'success');
            } else {
                showToast(`添加用户失败：${result.message}`, 'danger');
            }
        } catch (err) {
            showToast(`请求失败：${err.message}`, 'danger');
        }
    }

    async function manageUser() {
        const usernameEl = $('manageUserName');
        const actionEl = $('manageAction');
        const username = usernameEl ? usernameEl.value.trim() : '';
        const action = actionEl ? actionEl.value : '';
        if (!username) {
            showToast('请输入目标用户名', 'danger');
            return;
        }
        if (action === 'delete' || action === 'disable') {
            const label = action === 'delete' ? '删除' : '封禁';
            const confirmed = await confirmAction({
                title: `${label}用户`,
                message: `确定要${label}用户「${username}」吗？`,
                confirmText: `确认${label}`,
                danger: true
            });
            if (!confirmed) return;
        }
        try {
            const response = await fetch('/api/manage_user', {
                method: 'PUT',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ username, action })
            });
            const result = await response.json();
            if (result.success) {
                usernameEl.value = '';
                showToast('用户操作成功', 'success');
            } else {
                showToast(`操作失败：${result.message}`, 'danger');
            }
        } catch (err) {
            showToast(`请求失败：${err.message}`, 'danger');
        }
    }

    async function generateNewToken() {
        const confirmed = await confirmAction({
            title: '重置 API Token',
            message: '生成新 Token 后，旧 Token 将立即失效。是否继续？',
            confirmText: '确认重置',
            danger: false
        });
        if (!confirmed) return;

        try {
            const response = await fetch('/api/token', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' }
            });
            const result = await response.json();
            if (result.success) {
                const tokenBox = $('tokenResultBox');
                const tokenCode = $('tokenResultValue');
                if (tokenBox && tokenCode) {
                    tokenCode.textContent = result.data;
                    tokenBox.classList.add('is-visible');
                }
                showToast('新 Token 已生成', 'success');
            } else {
                showToast(`操作失败：${result.message}`, 'danger');
            }
        } catch (err) {
            showToast(`请求失败：${err.message}`, 'danger');
        }
    }

    function showGeneralModal(title, contentNode) {
        const titleEl = $('generalModalTitle');
        const bodyEl = $('generalModalContent');
        if (titleEl) titleEl.textContent = title;
        if (bodyEl) {
            bodyEl.replaceChildren();
            if (contentNode instanceof Node) {
                bodyEl.appendChild(contentNode);
            } else {
                bodyEl.textContent = String(contentNode ?? '');
            }
        }
        showModal('generalModal');
    }

    /* ---------- Initializers ---------- */
    function hydrateFileBadges() {
        document.querySelectorAll('.file-card').forEach((card) => {
            const nameEl = card.querySelector('.file-title-btn');
            const badge = card.querySelector('.file-ext');
            if (!nameEl || !badge) return;
            const ext = getFileExt(nameEl.textContent.trim());
            badge.dataset.family = EXT_FAMILIES[ext] || 'other';
            badge.textContent = ext ? ext.slice(0, 5).toUpperCase() : 'FILE';
        });
    }

    function syncThemeColorMeta() {
        const meta = document.querySelector('meta[name="theme-color"]');
        if (!meta || !window.matchMedia) return;
        const mq = window.matchMedia('(prefers-color-scheme: dark)');
        const apply = () => { meta.setAttribute('content', mq.matches ? '#070b14' : '#f4f6fb'); };
        apply();
        if (mq.addEventListener) {
            mq.addEventListener('change', apply);
        }
    }

    function bindNavigation() {
        document.querySelectorAll('.nav-burger').forEach((btn) => {
            btn.addEventListener('click', () => {
                const target = $(btn.dataset.target);
                if (!target) return;
                const active = btn.classList.toggle('is-active');
                target.classList.toggle('is-active', active);
                btn.setAttribute('aria-expanded', String(active));
            });
        });

        const userWrap = document.querySelector('.nav-user');
        const userBtn = document.querySelector('.nav-user-btn');
        if (userWrap && userBtn) {
            userBtn.addEventListener('click', (e) => {
                e.stopPropagation();
                const open = userWrap.classList.toggle('is-open');
                userBtn.setAttribute('aria-expanded', String(open));
            });
            document.addEventListener('click', (e) => {
                if (!userWrap.contains(e.target)) {
                    userWrap.classList.remove('is-open');
                    userBtn.setAttribute('aria-expanded', 'false');
                }
            });
        }
    }

    function bindUploadModal() {
        const modal = $('uploadModal');
        const dropZone = $('uploadDropZone');
        const fileInput = $('fileInput');
        if (!modal || !fileInput) return;

        fileInput.addEventListener('change', () => renderSelectedFiles(fileInput.files));

        if (dropZone) {
            dropZone.addEventListener('click', () => fileInput.click());
            dropZone.addEventListener('keydown', (e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                    e.preventDefault();
                    fileInput.click();
                }
            });
        }

        const setDrag = (active) => {
            if (dropZone) dropZone.classList.toggle('is-dragover', active);
        };

        modal.addEventListener('dragover', (e) => {
            e.preventDefault();
            setDrag(true);
        });
        modal.addEventListener('dragleave', (e) => {
            if (e.target === modal || e.target === dropZone) setDrag(false);
        });
        modal.addEventListener('drop', (e) => {
            e.preventDefault();
            setDrag(false);
            if (e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files.length > 0) {
                fileInput.files = e.dataTransfer.files;
                renderSelectedFiles(fileInput.files);
            }
        });
    }

    function bindImageDropZone() {
        const dropZone = $('imageDropZone');
        const imageInput = $('imageFileInput');
        if (!dropZone || !imageInput) return;

        imageInput.addEventListener('change', () => {
            if (imageInput.files && imageInput.files.length > 0) {
                uploadImages(imageInput.files);
                imageInput.value = '';
            }
        });

        dropZone.addEventListener('dragover', (e) => {
            e.preventDefault();
            dropZone.classList.add('is-dragover');
        });
        dropZone.addEventListener('dragleave', (e) => {
            if (!dropZone.contains(e.relatedTarget)) {
                dropZone.classList.remove('is-dragover');
            }
        });
        dropZone.addEventListener('drop', (e) => {
            e.preventDefault();
            dropZone.classList.remove('is-dragover');
            if (e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files.length > 0) {
                uploadImages(e.dataTransfer.files);
            }
        });

        document.addEventListener('paste', (e) => {
            const activeTag = document.activeElement ? document.activeElement.tagName : '';
            if (activeTag === 'INPUT' || activeTag === 'TEXTAREA') return;
            if (e.clipboardData && e.clipboardData.files && e.clipboardData.files.length > 0) {
                uploadImages(e.clipboardData.files);
            }
        });
    }

    function bindExplorerFilter() {
        const input = $('explorerFilterInput');
        const tbody = $('explorerTableBody');
        if (!input || !tbody) return;

        input.addEventListener('input', () => {
            const kw = input.value.trim().toLowerCase();
            tbody.querySelectorAll('tr').forEach((row) => {
                if (row.dataset.parentRow === 'true') {
                    row.hidden = false;
                    return;
                }
                const name = (row.dataset.name || '').toLowerCase();
                row.hidden = kw !== '' && !name.includes(kw);
            });
        });
    }

    function bindDelegatedActions() {
        document.addEventListener('click', async (e) => {
            const closeBtn = e.target.closest('[data-close-modal]');
            if (closeBtn) {
                closeModal(closeBtn.dataset.closeModal);
                return;
            }

            const togglePw = e.target.closest('[data-toggle-password]');
            if (togglePw) {
                const target = $(togglePw.dataset.togglePassword);
                if (target) {
                    const showing = target.type === 'text';
                    target.type = showing ? 'password' : 'text';
                    togglePw.setAttribute('aria-label', showing ? '显示密码' : '隐藏密码');
                }
                return;
            }

            const actionEl = e.target.closest('[data-action]');
            if (!actionEl) return;

            const action = actionEl.dataset.action;
            switch (action) {
                case 'open-upload':
                    showUploadModal();
                    break;
                case 'choose-file': {
                    const input = $('fileInput');
                    if (input) input.click();
                    break;
                }
                case 'submit-upload':
                    uploadFile();
                    break;
                case 'cancel-upload':
                    cancelUpload();
                    break;
                case 'preview-file':
                    displayFile(actionEl.dataset.link, actionEl.dataset.filename);
                    break;
                case 'delete-file':
                    deleteFile(actionEl.dataset.id, actionEl.dataset.link, actionEl.dataset.filename);
                    break;
                case 'show-qrcode':
                    showQRCode(actionEl.dataset.link);
                    break;
                case 'copy-link':
                    copyLink(actionEl.dataset.link);
                    break;
                case 'count-download':
                    updateDownloadCounter(actionEl.dataset.counterId);
                    break;
                case 'pick-image': {
                    const imgInput = $('imageFileInput');
                    if (imgInput) imgInput.click();
                    break;
                }
                case 'confirm-ok':
                    if (confirmResolver) {
                        const resolve = confirmResolver;
                        confirmResolver = null;
                        closeModal('confirmModal');
                        resolve(true);
                    }
                    break;
                case 'copy-target': {
                    const target = $(actionEl.dataset.target);
                    if (target) {
                        const text = 'value' in target ? target.value : target.textContent;
                        const ok = await copyText(text);
                        if (actionEl.dataset.copiedLabel && ok) {
                            const orig = actionEl.textContent;
                            actionEl.textContent = actionEl.dataset.copiedLabel;
                            setTimeout(() => { actionEl.textContent = orig; }, 1600);
                        }
                        showToast(ok ? '已复制到剪贴板' : '复制失败', ok ? 'success' : 'danger');
                    }
                    break;
                }
                case 'dismiss-notice': {
                    const notice = $('notice');
                    if (notice) notice.classList.add('is-hidden');
                    break;
                }
                case 'history-back':
                    window.history.back();
                    break;
                default:
                    break;
            }
        });

        document.addEventListener('keydown', (e) => {
            if (e.key === 'Escape') {
                if (closeTopModal()) return;
                const userWrap = document.querySelector('.nav-user.is-open');
                if (userWrap) userWrap.classList.remove('is-open');
            }
        });
    }

    function init() {
        syncThemeColorMeta();
        hydrateFileBadges();
        bindNavigation();
        bindUploadModal();
        bindImageDropZone();
        bindExplorerFilter();
        bindDelegatedActions();
    }

    document.addEventListener('DOMContentLoaded', init);

    window.GoFile = {
        showToast,
        showMessage,
        copyText,
        copyLink,
        showModal,
        closeModal,
        confirmAction,
        showGeneralModal,
        showUploadModal,
        displayFile,
        showQRCode,
        updateOption,
        updateUser,
        createUser,
        manageUser,
        generateNewToken,
        deleteImage
    };
})();
