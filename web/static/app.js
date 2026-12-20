"use strict";

const dictionaries = {
  cn_words: {
    name: "中文词", word: "词条", code: "拼音",
    example: "输入法", hint: "shu ru fa，用空格分隔音节",
    invalid: "词条只能包含汉字，拼音须用空格分隔，每个汉字对应一个音节。",
  },
  en_words: {
    name: "英文词", word: "词条", code: "英文编码",
    example: "Minecraft", hint: "Minecraft",
    invalid: "词条只能包含字母和空格，英文编码只能包含字母。",
  },
  phrases: {
    name: "快捷短语", word: "短语内容", code: "缩写",
    example: "稍后联系", hint: "shlx",
    invalid: "请填写短语内容和缩写。",
  },
};

const byId = id => document.getElementById(id);
const tabs = document.querySelectorAll("nav button");
const panel = document.querySelector(".panel");
const search = byId("search");
const filter = byId("category");
const rows = byId("entries");
const more = byId("more");
const dialog = document.querySelector("dialog");
const editor = byId("editor");
const word = byId("word");
const code = byId("code");
const weight = byId("weight");
const category = byId("entry-category");
const submit = byId("submit");
const dateFormat = new Intl.DateTimeFormat("zh-CN", {
  year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit",
});

let active = "cn_words";
let categories;
let entries;
let loading;
let noticeTimer;

function showDictionary(name) {
  active = name;
  document.body.dataset.dict = name;
  const dict = dictionaries[name];
  byId("export").href = "/dicts/export/" + name;
  byId("word-heading").textContent = dict.word;
  byId("code-heading").textContent = dict.code;
  search.placeholder = "搜索" + dict.word + "或" + dict.code;
  search.value = filter.value = "";
}

async function request(url, options) {
  const response = await fetch(url, options);
  if (!response.ok) throw new Error("HTTP " + response.status);
  if (options?.method !== "DELETE") return response.json();
}

async function load(name = active) {
  // A slow response from a previous tab must not replace the current dictionary.
  loading?.abort();
  loading = new AbortController();
  const {signal} = loading;
  for (const tab of tabs) {
    tab.setAttribute("aria-pressed", tab.dataset.name === name);
  }
  // Keep the previous view in place, but don't let users act on stale entries.
  panel.inert = byId("export").inert = true;
  byId("add").disabled = true;
  try {
    if (!categories) {
      const data = await request("/dicts/category", {signal});
      if (signal.aborted) return;
      categories = data;
      for (const [id, label] of Object.entries(categories)) {
        filter.add(new Option(label, id));
        category.add(new Option(label, id));
      }
    }
    const data = await request("/dicts/dict/" + name, {signal});
    if (signal.aborted) return;
    entries = data.sort((a, b) => Date.parse(b.updated_at) - Date.parse(a.updated_at) || b.id - a.id);
  } catch {
    if (signal.aborted) return;
    entries = null;
  }

  if (active !== name) showDictionary(name);
  panel.inert = byId("export").inert = false;
  byId("add").disabled = !entries;
  render();
}

function showEmpty(message, label, action) {
  byId("empty").hidden = false;
  byId("status").textContent = message;
  const button = byId("empty-action");
  button.hidden = !action;
  button.textContent = label;
  button.onclick = action;
}

function reading(entry) {
  return entry.reading ?? entry.abbr ?? "";
}

function render() {
  rows.replaceChildren();
  if (!entries) {
    more.hidden = true;
    byId("count").textContent = "";
    showEmpty("词典加载失败", "重新加载", () => load());
    return;
  }
  const term = search.value.trim().toLowerCase();
  const matches = entries.filter(entry =>
    (!filter.value || entry.category === Number(filter.value)) &&
    (!term || entry.word.toLowerCase().includes(term) || reading(entry).toLowerCase().includes(term))
  );
  byId("count").textContent = "共 " + matches.length + " 条";
  if (matches.length) {
    byId("empty").hidden = true;
  } else if (term || filter.value) {
    showEmpty("没有匹配的词条", "清除筛选", () => {
      search.value = filter.value = "";
      render();
    });
  } else {
    showEmpty("还没有词条", "添加第一个" + dictionaries[active].name, () => openEditor());
  }

  more.onclick = () => appendRows(matches);
  appendRows(matches);
}

function appendRows(matches) {
  const start = rows.childElementCount;
  const fragment = document.createDocumentFragment();
  for (const entry of matches.slice(start, start + 100)) {
    const row = byId("row").content.firstElementChild.cloneNode(true);
    row.querySelector(".word").textContent = entry.word;
    row.querySelector(".code").textContent = reading(entry);
    row.querySelector(".weight").textContent = entry.weight ?? "";
    const badge = row.querySelector(".category span");
    badge.textContent = categories[entry.category] ?? "分类 " + entry.category;
    badge.dataset.id = entry.category;
    const time = row.querySelector("time");
    time.dateTime = entry.updated_at;
    time.textContent = dateFormat.format(new Date(entry.updated_at));
    row.querySelector(".edit").onclick = () => openEditor(entry);
    row.querySelector(".remove").onclick = () => openEditor(entry, true);
    fragment.append(row);
  }
  rows.append(fragment);
  more.hidden = rows.childElementCount >= matches.length;
}

let selected;

function openEditor(entry, deleting = false) {
  byId("notice").hidden = true;
  selected = entry;
  const dict = dictionaries[active];
  byId("title").textContent = deleting ? "删除词条" : (entry ? "编辑" : "新增") + dict.name;
  byId("warning").hidden = !deleting;
  byId("warning").textContent = deleting ? "确定删除「" + entry.word + "」吗？删除后无法恢复。" : "";
  const fields = editor.querySelector("fieldset");
  fields.hidden = fields.disabled = deleting;
  byId("word-label").textContent = dict.word;
  byId("code-label").textContent = dict.code;
  word.readOnly = Boolean(entry);
  word.placeholder = "例如 " + dict.example;
  word.value = entry?.word ?? "";
  code.placeholder = "例如 " + dict.hint;
  code.value = entry ? reading(entry) : "";
  weight.disabled = active !== "cn_words";
  weight.value = entry?.weight ?? 999;
  category.value = entry?.category ?? filter.value;
  byId("error").hidden = byId("duplicate").hidden = true;
  submit.classList.toggle("danger", deleting);
  submit.textContent = deleting ? "确认删除" : "保存";
  if (!dialog.open) dialog.showModal();
  (deleting ? byId("cancel") : entry ? code : word).focus();
}

function checkDuplicate() {
  const value = word.value.trim();
  const duplicate = entries.find(entry => entry.word === value);
  byId("duplicate").hidden = !duplicate;
  byId("edit-existing").onclick = () => openEditor(duplicate);
  return duplicate;
}
word.oninput = checkDuplicate;

function notify(message) {
  const notice = byId("notice");
  clearTimeout(noticeTimer);
  notice.textContent = message;
  notice.hidden = false;
  noticeTimer = setTimeout(() => { notice.hidden = true; }, 2200);
}

editor.onsubmit = async event => {
  event.preventDefault();
  if (submit.disabled) return;
  const deleting = !byId("warning").hidden;
  const url = "/dicts/dict/" + active;
  const error = byId("error");
  error.hidden = true;
  if (!selected && checkDuplicate()) {
    word.focus();
    return;
  }
  submit.disabled = editor.inert = true;
  try {
    if (deleting) {
      await request(url, {method: "DELETE", body: new URLSearchParams({id: selected.id})});
    } else {
      const input = {
        word: selected ? selected.word : word.value.trim(),
        reading: code.value.trim(),
        category: Number(category.value),
      };
      if (!weight.disabled) input.weight = weight.valueAsNumber;
      const result = await request(url, {
        method: "POST",
        headers: {"Content-Type": "application/json"},
        body: JSON.stringify([input]),
      });
      if (result.error_words.length) {
        error.textContent = dictionaries[active].invalid;
        error.hidden = false;
        return;
      }
    }
    dialog.close();
    notify(deleting ? "词条已删除" : "词条已保存");
    load();
  } catch {
    error.textContent = (deleting ? "删除" : "保存") + "失败，请检查连接后重试。";
    error.hidden = false;
  } finally {
    submit.disabled = editor.inert = false;
  }
};

dialog.oncancel = event => { if (submit.disabled) event.preventDefault(); };
byId("cancel").onclick = byId("close-dialog").onclick = () => dialog.close();
byId("add").onclick = () => openEditor();
byId("reload").onclick = () => load();
search.oninput = filter.onchange = render;
for (const tab of tabs) {
  tab.onclick = () => {
    if (tab.getAttribute("aria-pressed") !== "true") load(tab.dataset.name);
  };
}
load();
