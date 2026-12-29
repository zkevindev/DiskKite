const $ = (selector) => document.querySelector(selector);
const all = (selector) => [...document.querySelectorAll(selector)];

const menu = $('#menu');
const toggle = $('#toggle');
function showMenu(open) {
  menu.classList.toggle('open', open);
  toggle.setAttribute('aria-expanded', String(open));
}
toggle.onclick = () => showMenu(!menu.classList.contains('open'));
document.addEventListener('click', (e) => {
  if (!toggle.contains(e.target)) showMenu(false);
});
document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape' && menu.classList.contains('open')) {
    showMenu(false);
    toggle.focus();
  }
});

const player = $('#player');
const film = $('video');
all('[data-watch]').forEach((link) => {
  link.onclick = (e) => {
    if (!player.showModal) return;
    e.preventDefault();
    player.showModal();
    film.currentTime = 0;
    film.play().catch(() => {});
  };
});
player.onclose = () => film.pause();
const lightbox = $('#lightbox');
all('[data-zoom]').forEach((link) => {
  link.onclick = (e) => {
    if (!lightbox.showModal) return;
    e.preventDefault();
    $('#lightbox a').href = $('#lightbox img').src = link.href;
    $('#lightbox img').alt = link.querySelector('img').alt;
    lightbox.showModal();
  };
});
all('dialog').forEach((dialog) => {
  dialog.querySelector('button').onclick = () => dialog.close();
  dialog.onclick = (e) => {
    if (e.target === dialog) dialog.close();
  };
});

const topics = all('.topics details');
topics.forEach((item) => {
  item.querySelector('summary').onclick = (event) => {
    event.preventDefault();
    topics.forEach((other) => {
      other.open = item === other;
    });
    $('.example').href = $('.example img').src = 'images/' + item.dataset.image;
    $('.example img').alt = item.dataset.alt;
  };
});

const downloads = {
  mac: [
    'macos',
    'zip',
    ['Apple 芯片', 'Intel 芯片'],
    ['arm64', 'amd64'],
    $('#requirements').textContent,
    $('#signature').textContent,
  ],
  win: [
    'windows',
    'zip',
    ['Windows x64', 'ARM64'],
    ['amd64', 'arm64'],
    '解压后打开 DiskKite.exe。命令行请使用 DiskKite-cli.exe。',
    '未做发布者签名，首次运行可能出现系统提示。',
  ],
  linux: [
    'linux',
    'tar.gz',
    ['x86_64', 'ARM64'],
    ['amd64', 'arm64'],
    '图形界面需要 GTK 3。解压后在终端运行 ./DiskKite。',
    'ARM64 适用于 aarch64 设备。',
  ],
};
const base = $('#packages a').href.split('-macos-')[0];
function chooseOS(os) {
  const [platform, format, labels, archs, requirements, notice] = downloads[os];
  all('[data-platform]').forEach((b) => b.setAttribute('aria-pressed', String(os === b.dataset.platform)));
  all('#packages a').forEach((a, i) => {
    a.href = `${base}-${platform}-${archs[i]}.${format}`;
    a.querySelector('span').textContent = labels[i];
  });
  $('#requirements').textContent = requirements;
  $('#signature').textContent = notice;
}
all('[data-platform], [data-os]').forEach((el) => {
  el.onclick = () => chooseOS(el.dataset.platform || el.dataset.os);
});
const system = navigator.userAgentData?.platform || navigator.platform || '';
chooseOS(
  /win/i.test(system)
    ? 'win'
    : /linux/i.test(system) && !/android/i.test(navigator.userAgent)
      ? 'linux'
      : 'mac',
);
