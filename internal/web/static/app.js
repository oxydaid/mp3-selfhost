(() => {
  const $ = (s) => document.querySelector(s);
  const maxBytes = Number(document.body.dataset.maxMb) * 1024 * 1024;
  const toastEl = $('#toast');
  let toastTimer;

  function toast(msg) {
    toastEl.textContent = msg;
    toastEl.classList.add('show');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => toastEl.classList.remove('show'), 2000);
  }

  // ---- Upload ----
  function readDuration(file) {
    return new Promise((resolve) => {
      const a = new Audio();
      const url = URL.createObjectURL(file);
      const done = (d) => { URL.revokeObjectURL(url); resolve(d); };
      a.preload = 'metadata';
      a.onloadedmetadata = () => done(isFinite(a.duration) ? Math.round(a.duration) : 0);
      a.onerror = () => done(0);
      a.src = url;
    });
  }

  function send(file, duration, bar) {
    return new Promise((resolve, reject) => {
      const fd = new FormData();
      fd.append('file', file);
      fd.append('duration', duration);
      const xhr = new XMLHttpRequest();
      xhr.open('POST', '/tracks');
      xhr.upload.onprogress = (e) => { if (e.lengthComputable) bar.value = e.loaded / e.total; };
      xhr.onload = () => xhr.status === 201 ? resolve() : reject(new Error(xhr.responseText.trim() || xhr.status));
      xhr.onerror = () => reject(new Error('koneksi gagal'));
      xhr.send(fd);
    });
  }

  async function uploadAll(files) {
    let ok = 0;
    for (const file of files) { // satu per satu, sesuai batas Cloudflare
      const li = document.createElement('li');
      li.textContent = file.name;
      const bar = document.createElement('progress');
      bar.max = 1; bar.value = 0;
      li.append(bar);
      $('#uploads').append(li);
      try {
        if (!/\.mp3$/i.test(file.name)) throw new Error('bukan file .mp3');
        if (file.size > maxBytes) throw new Error('melebihi batas ukuran');
        await send(file, await readDuration(file), bar);
        ok++;
      } catch (e) {
        li.append(' - gagal: ' + e.message);
        li.classList.add('err');
      }
    }
    if (ok) { toast(ok + ' file terunggah'); setTimeout(() => location.reload(), 800); }
  }

  const drop = $('#drop');
  ['dragenter', 'dragover'].forEach((ev) => drop.addEventListener(ev, (e) => { e.preventDefault(); drop.classList.add('over'); }));
  ['dragleave', 'drop'].forEach((ev) => drop.addEventListener(ev, (e) => { e.preventDefault(); drop.classList.remove('over'); }));
  drop.addEventListener('drop', (e) => uploadAll([...e.dataTransfer.files]));
  $('#picker').addEventListener('change', (e) => { uploadAll([...e.target.files]); e.target.value = ''; });

  // ---- Aksi baris ----
  async function call(method, url, body) {
    const res = await fetch(url, {
      method,
      headers: body ? { 'Content-Type': 'application/json' } : {},
      body: body && JSON.stringify(body),
    });
    if (!res.ok) throw new Error((await res.text()).trim());
  }

  document.addEventListener('click', async (e) => {
    const btn = e.target.closest('button[data-act]');
    if (!btn) return;
    const row = btn.closest('tr');
    const { id, url } = row.dataset;
    const title = row.querySelector('.title').textContent;
    try {
      if (btn.dataset.act === 'copy') {
        await navigator.clipboard.writeText(url);
        toast('Link disalin');
      } else if (btn.dataset.act === 'rename') {
        const next = prompt('Judul baru:', title);
        if (next === null || !next.trim()) return;
        await call('PATCH', '/tracks/' + id, { title: next });
        row.querySelector('.title').textContent = next.trim();
        toast('Judul diubah');
      } else if (btn.dataset.act === 'delete') {
        if (!confirm('Hapus "' + title + '"? Link akan mati.')) return;
        await call('DELETE', '/tracks/' + id);
        row.remove();
        toast('Lagu dihapus');
      }
    } catch (err) {
      toast('Gagal: ' + err.message);
    }
  });
})();
