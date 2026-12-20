(() => {
  const button = document.querySelector('[data-video-play]');
  const video = document.querySelector('[data-portfolio-video]');
  if (!button || !video) return;
  button.hidden = false;
  button.addEventListener('click', () => {
    if (!video.src) video.src = button.dataset.videoSrc;
    video.play().catch(() => {
      document.querySelector('[data-video-status]').textContent = 'Playback is unavailable. The dated stills and transcript remain below.';
    });
  });
})();
