import settings from './settings.js';

const get = (selector) => document.querySelector(selector);
const form = get('#controls');
const status = get('#status');
const run = form.querySelector('button');
const chart = get('#chart');
const download = get('#download');
let exportUrl;

function element(tag, text, className) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  if (className) node.className = className;
  return node;
}

for (const control of settings.controls) {
  const field = element('div', undefined, 'field');
  const label = element('label', control.label);
  label.htmlFor = control.name;
  const input = element(control.options ? 'select' : 'input');
  input.name = input.id = control.name;
  if (control.options) {
    for (const [value, title] of control.options) {
      const option = element('option', title);
      option.value = value;
      input.append(option);
    }
  } else {
    input.type = control.type ?? 'number';
    for (const attr of ['min', 'max', 'step']) {
      if (control[attr] !== undefined) input.setAttribute(attr, control[attr]);
    }
    input.required = true;
  }
  input.value = control.value;
  field.append(label, input);
  get('#fields').append(field);
}

function renderChart(spec) {
  const figure = get('#figure');
  chart.replaceChildren();
  figure.hidden = !spec?.points?.length;
  if (figure.hidden) return;
  get('#caption').textContent = spec.title;
  const detail = element('div', 'Select a mark to inspect its value.', 'chart-detail');
  detail.setAttribute('role', 'status');
  const isHeat = settings.chart === 'heat';
  const marks = element('div', undefined, isHeat ? 'heat' : '');
  if (isHeat) marks.style.setProperty('--columns', spec.columns);
  const max = Math.max(1, ...spec.points.map(({ value }) => Math.abs(value)));
  for (const { label, value, detail: explanation } of spec.points) {
    const button = element('button', undefined, isHeat ? 'cell' : 'bar');
    button.type = 'button';
    button.setAttribute('aria-label', `${label}: ${value}`);
    button.setAttribute('aria-pressed', 'false');
    const percent = 100 * Math.abs(value) / max;
    if (isHeat) {
      button.style.setProperty('--share', `${percent * 0.92}%`);
    } else {
      const track = element('span', undefined, 'track');
      const bar = element('span', undefined, 'fill');
      bar.style.setProperty('--share', `${percent}%`);
      track.append(bar);
      button.append(element('span', label), track, element('strong', value));
    }
    button.addEventListener('click', () => {
      marks.querySelector('[aria-pressed="true"]')?.setAttribute('aria-pressed', 'false');
      button.setAttribute('aria-pressed', 'true');
      detail.textContent = explanation ?? `${label} · ${value}`;
    });
    marks.append(button);
  }
  chart.append(marks, detail);
}

function csvCell(value) {
  let data = String(value ?? '');
  if (typeof value === 'string' && /^[\t\r\n\s]*[=+\-@]/.test(data)) data = "'" + data;
  return '"' + data.replaceAll('"', '""') + '"';
}

function render(result) {
  get('#metrics').replaceChildren(...result.metrics.map(([name, value]) => {
    const metric = element('div', undefined, 'metric');
    metric.append(element('dt', name), element('dd', value));
    return metric;
  }));
  renderChart(result.chart);
  get('#table-caption').textContent = result.table.title;
  const headers = element('tr');
  for (const name of result.table.columns) {
    const heading = element('th', name);
    heading.scope = 'col';
    headers.append(heading);
  }
  get('thead').replaceChildren(headers);
  const rows = result.table.rows.map((row) => {
    const record = element('tr');
    record.append(...row.map((value) => element('td', value ?? '—')));
    return record;
  });
  get('tbody').replaceChildren(...rows);
  get('#table-wrap').hidden = false;
  if (settings.download) {
    if (exportUrl) URL.revokeObjectURL(exportUrl);
    const csv = [result.table.columns, ...result.table.rows].map((row) => row.map(csvCell).join(',')).join('\r\n');
    exportUrl = URL.createObjectURL(new Blob([csv], { type: 'text/csv' }));
    download.href = exportUrl;
    download.download = settings.download + '.csv';
    download.hidden = false;
  }
  status.textContent = result.summary;
}

async function refresh() {
  run.disabled = true;
  form.setAttribute('aria-busy', 'true');
  status.removeAttribute('data-error');
  status.textContent = 'Running comparison…';
  try {
    const query = new URLSearchParams(new FormData(form));
    const response = await fetch('/api/run?' + query);
    const result = await response.json();
    if (!response.ok) throw new Error(result.error ?? 'The comparison could not be completed.');
    render(result);
  } catch (error) {
    status.textContent = `Could not load results. ${error.message}`;
    status.dataset.error = '';
    get('#metrics').replaceChildren();
    get('#figure').hidden = get('#table-wrap').hidden = download.hidden = true;
  } finally {
    run.disabled = false;
    form.removeAttribute('aria-busy');
  }
}

form.addEventListener('submit', (event) => {
  event.preventDefault();
  if (!run.disabled) refresh();
});
refresh();
