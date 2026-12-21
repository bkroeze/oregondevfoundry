for (const player of document.querySelectorAll('[data-portfolio-player]')) {
  const button = player.querySelector('[data-video-play]');
  const video = player.querySelector('[data-portfolio-video]');
  const poster = player.querySelector('[data-video-poster]');
  const status = player.querySelector('[data-video-status]');
  const playbackFailed = () => {
    if (video.hidden) return;
    const restoreFocus = player.contains(document.activeElement);
    video.hidden = true;
    video.removeAttribute('src');
    video.load();
    poster.hidden = false;
    button.hidden = false;
    status.textContent = 'Playback is unavailable. The dated stills and transcript remain below.';
    if (restoreFocus) button.focus();
  };
  video.addEventListener('error', playbackFailed);
  button.hidden = false;
  button.addEventListener('click', () => {
    status.textContent = '';
    if (!video.src) video.src = button.dataset.videoSrc;
    poster.hidden = true;
    button.hidden = true;
    video.hidden = false;
    video.focus();
    video.play().catch(playbackFailed);
  });
}
