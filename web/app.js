// ---- State ----
let replyParentId = null;
let currentSearchQuery = "";

// ---- Init ----
document.addEventListener("DOMContentLoaded", () => {
    loadComments();
    setupEventListeners();
});

function setupEventListeners() {
    document.getElementById("search-btn").addEventListener("click", search);
    document.getElementById("clear-search-btn").addEventListener("click", clearSearch);
    document.getElementById("search-input").addEventListener("keydown", (e) => {
        if (e.key === "Enter") search();
    });
    document.getElementById("submit-root").addEventListener("click", createRootComment);
    document.getElementById("submit-reply").addEventListener("click", submitReply);
    document.getElementById("cancel-reply").addEventListener("click", closeReplyModal);
}

// ---- API ----
async function api(method, path, body = null) {
    const opts = {
        method,
        headers: body ? { "Content-Type": "application/json" } : {},
    };
    if (body) opts.body = JSON.stringify(body);

    const resp = await fetch(path, opts);
    if (resp.status === 204) return null;

    const data = await resp.json();
    if (!resp.ok) throw new Error(data.error || data.message || `HTTP ${resp.status}`);
    return data;
}

// ---- Load & Render ----
async function loadComments(parentId = null) {
    const container = document.getElementById("tree-container");
    container.innerHTML = '<p class="loading">Загрузка...</p>';

    try {
        const url = parentId ? `/comments?parent=${parentId}` : "/comments";
        const data = await api("GET", url);
        renderTree(data.tree, container);
    } catch (err) {
        container.innerHTML = `<p class="error">Ошибка загрузки: ${err.message}</p>`;
    }
}

function renderTree(comments, container) {
    if (!comments || comments.length === 0) {
        container.innerHTML = '<p style="color:#999;text-align:center;padding:30px;">Комментариев пока нет. Будьте первым!</p>';
        return;
    }
    container.innerHTML = "";
    comments.forEach(c => container.appendChild(createCommentElement(c)));
}

function createCommentElement(c) {
    const div = document.createElement("div");
    div.className = `comment level-${Math.min(c.level || 0, 4)}`;
    div.style.paddingLeft = `${(c.level || 0) * 28 + 12}px`;
    div.id = `comment-${c.id}`;

    const meta = document.createElement("div");
    meta.className = "comment-meta";

    const author = document.createElement("span");
    author.className = "comment-author";
    author.textContent = c.author || "Аноним";

    const date = document.createElement("span");
    date.textContent = ` • ${formatDate(c.created_at)}`;

    meta.appendChild(author);
    meta.appendChild(date);

    const body = document.createElement("div");
    body.className = "comment-body";
    body.innerHTML = escapeHtml(c.body);

    const actions = document.createElement("div");
    actions.className = "comment-actions";

    const replyBtn = document.createElement("button");
    replyBtn.className = "reply-btn";
    replyBtn.textContent = "↳ Ответить";
    replyBtn.addEventListener("click", () => openReplyModal(c.id));

    const deleteBtn = document.createElement("button");
    deleteBtn.className = "danger";
    deleteBtn.textContent = "Удалить";
    deleteBtn.addEventListener("click", () => deleteComment(c.id));

    actions.appendChild(replyBtn);
    actions.appendChild(deleteBtn);

    div.appendChild(meta);
    div.appendChild(body);
    div.appendChild(actions);

    return div;
}

// ---- Search ----
async function search() {
    const query = document.getElementById("search-input").value.trim();
    if (!query) return;

    currentSearchQuery = query;
    document.getElementById("search-results").classList.remove("hidden");
    document.getElementById("search-query").textContent = `«${query}»`;
    document.getElementById("comments-tree").querySelector("h2").textContent = "Комментарии";

    const list = document.getElementById("search-list");
    list.innerHTML = '<p class="loading">Поиск...</p>';

    try {
        const data = await api("GET", `/comments/search?q=${encodeURIComponent(query)}`);
        renderSearchResults(data.comments, data.query);
    } catch (err) {
        list.innerHTML = `<p class="error">Ошибка поиска: ${err.message}</p>`;
    }
}

function renderSearchResults(comments, query) {
    const list = document.getElementById("search-list");
    if (!comments || comments.length === 0) {
        list.innerHTML = '<p style="color:#999;text-align:center;padding:20px;">Ничего не найдено.</p>';
        return;
    }
    list.innerHTML = "";
    comments.forEach(c => list.appendChild(createSearchResultElement(c, query)));
}

function createSearchResultElement(c) {
    const div = document.createElement("div");
    div.className = "comment";
    div.id = `search-${c.id}`;

    // Breadcrumb
    if (c.parents && c.parents.length > 0) {
        const bc = document.createElement("div");
        bc.className = "breadcrumb";
        const parts = [...c.parents].reverse();
        parts.forEach((p, i) => {
            const span = document.createElement("span");
            span.textContent = p.author || "Аноним";
            span.style.cursor = "pointer";
            span.addEventListener("click", () => {
                document.getElementById(`comment-${p.id}`)?.scrollIntoView({ behavior: "smooth" });
            });
            bc.appendChild(span);
            if (i < parts.length - 1) {
                const sep = document.createElement("span");
                sep.className = "sep";
                sep.textContent = "→";
                bc.appendChild(sep);
            }
        });
        div.appendChild(bc);
    }

    const meta = document.createElement("div");
    meta.className = "comment-meta";
    meta.innerHTML = `<span class="comment-author">${escapeHtml(c.author || "Аноним")}</span> • ${formatDate(c.created_at)}`;
    div.appendChild(meta);

    const body = document.createElement("div");
    body.className = "comment-body";
    body.innerHTML = c.snippet || escapeHtml(c.body);
    div.appendChild(body);

    const actions = document.createElement("div");
    actions.className = "comment-actions";
    const deleteBtn = document.createElement("button");
    deleteBtn.className = "danger";
    deleteBtn.textContent = "Удалить";
    deleteBtn.addEventListener("click", () => deleteComment(c.id));
    actions.appendChild(deleteBtn);
    div.appendChild(actions);

    return div;
}

function clearSearch() {
    document.getElementById("search-input").value = "";
    document.getElementById("search-results").classList.add("hidden");
    document.getElementById("comments-tree").querySelector("h2").textContent = "Комментарии";
    currentSearchQuery = "";
    loadComments();
}

// ---- Create ----
async function createRootComment() {
    const author = document.getElementById("new-author").value.trim();
    const body = document.getElementById("new-body").value.trim();
    const errorEl = document.getElementById("form-error");

    if (!author || !body) {
        showError(errorEl, "Имя и текст обязательны");
        return;
    }

    try {
        await api("POST", "/comments", { author, body });
        document.getElementById("new-author").value = "";
        document.getElementById("new-body").value = "";
        hideError(errorEl);
        loadComments();
    } catch (err) {
        showError(errorEl, err.message);
    }
}

// ---- Reply ----
function openReplyModal(parentId) {
    replyParentId = parentId;
    document.getElementById("reply-author").value = "";
    document.getElementById("reply-body").value = "";
    hideError(document.getElementById("reply-error"));
    document.getElementById("reply-modal").classList.remove("hidden");
    document.getElementById("reply-author").focus();
}

function closeReplyModal() {
    replyParentId = null;
    document.getElementById("reply-modal").classList.add("hidden");
}

async function submitReply() {
    const author = document.getElementById("reply-author").value.trim();
    const body = document.getElementById("reply-body").value.trim();
    const errorEl = document.getElementById("reply-error");

    if (!author || !body) {
        showError(errorEl, "Имя и текст обязательны");
        return;
    }

    try {
        await api("POST", "/comments", { parent_id: replyParentId, author, body });
        closeReplyModal();
        if (currentSearchQuery) {
            search();
        } else {
            loadComments();
        }
    } catch (err) {
        showError(errorEl, err.message);
    }
}

// ---- Delete ----
async function deleteComment(id) {
    if (!confirm("Удалить комментарий и все ответы на него?")) return;

    try {
        await api("DELETE", `/comments/${id}`);
        if (currentSearchQuery) {
            search();
        } else {
            loadComments();
        }
    } catch (err) {
        alert(`Ошибка удаления: ${err.message}`);
    }
}

// ---- Helpers ----
function formatDate(isoStr) {
    if (!isoStr) return "";
    const d = new Date(isoStr.replace(" ", "T") + "Z");
    return d.toLocaleString("ru-RU", {
        day: "2-digit",
        month: "2-digit",
        year: "numeric",
        hour: "2-digit",
        minute: "2-digit",
    });
}

function escapeHtml(str) {
    const div = document.createElement("div");
    div.textContent = str;
    return div.innerHTML;
}

function showError(el, msg) {
    el.textContent = msg;
    el.classList.remove("hidden");
}

function hideError(el) {
    el.textContent = "";
    el.classList.add("hidden");
}

// Close modal on Escape
document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") closeReplyModal();
});
