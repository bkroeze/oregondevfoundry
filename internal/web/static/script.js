const menuButton = document.querySelector('.menu-button');
const nav = document.querySelector('#site-nav');

menuButton?.addEventListener('click', () => {
  const open = menuButton.getAttribute('aria-expanded') !== 'true';
  menuButton.setAttribute('aria-expanded', String(open));
  menuButton.textContent = open ? 'Close' : 'Menu';
  nav.classList.toggle('open', open);
});

nav?.addEventListener('click', (event) => {
  if (!event.target.closest('a')) return;
  menuButton?.setAttribute('aria-expanded', 'false');
  if (menuButton) menuButton.textContent = 'Menu';
  nav.classList.remove('open');
});

const year = document.querySelector('[data-year]');
if (year) year.textContent = new Date().getFullYear();

document.body.addEventListener('htmx:afterSwap', (event) => {
  const target = event.detail.target;
  if (target.id === 'contact-form' && window.turnstile) window.turnstile.render(target.querySelector('.cf-turnstile'));
});

const formatCommerceMoney = (cents, currency) => {
  const amount = Number.isFinite(cents) ? cents / 100 : 0;
  try {
    return new Intl.NumberFormat(undefined, {
      style: 'currency',
      currency: (currency || 'USD').toUpperCase(),
    }).format(amount);
  } catch {
    return new Intl.NumberFormat(undefined, {
      style: 'currency',
      currency: 'USD',
    }).format(amount);
  }
};

document.querySelectorAll('[data-price-form]').forEach((form) => {
  const output = form.querySelector('[data-product-price]');
  if (!output) return;

  const updatePrice = () => {
    const baseCents = Number.parseInt(form.dataset.basePriceCents || '0', 10);
    const replacement = form.querySelector('[data-price-mode="replace"]:checked');
    let itemCents = replacement
      ? Number.parseInt(replacement.dataset.priceCents || '0', 10)
      : baseCents;

    let orderCents = 0;
    form.querySelectorAll('[data-price-mode="add"]:checked').forEach((input) => {
      const cents = Number.parseInt(input.dataset.priceCents || '0', 10);
      if (input.dataset.priceScope === 'order') orderCents += cents;
      else itemCents += cents;
    });

    const quantityInput = form.querySelector('input[name="quantity"]');
    const quantity = quantityInput
      ? Math.max(1, Number.parseInt(quantityInput.value || '1', 10) || 1)
      : 1;
    output.textContent = formatCommerceMoney((itemCents * quantity) + orderCents, form.dataset.currency);
  };

  form.addEventListener('change', updatePrice);
  form.addEventListener('input', (event) => {
    if (event.target.matches('input[name="quantity"]')) updatePrice();
  });
  updatePrice();
});

const mountEmbeddedCheckout = async () => {
  const mountPoint = document.querySelector('[data-stripe-checkout]');
  if (!mountPoint) return;

  const status = document.querySelector('#stripe-checkout-status');
  const setStatus = (message, isError = false) => {
    if (!status) return;
    status.textContent = message;
    status.classList.toggle('commerce-notice', isError);
    status.classList.toggle('commerce-notice-error', isError);
  };

  const publishableKey = mountPoint.dataset.publishableKey;
  const clientSecret = mountPoint.dataset.clientSecret;
  if (!publishableKey || !clientSecret) {
    setStatus('The secure payment form is unavailable. Please return to the cart and try again.', true);
    return;
  }
  if (typeof window.Stripe !== 'function') {
    setStatus('The secure payment service did not load. Check your connection and reload this page.', true);
    return;
  }

  try {
    const stripe = window.Stripe(publishableKey);
    const checkout = await stripe.initEmbeddedCheckout({
      fetchClientSecret: async () => clientSecret,
    });
    checkout.mount(mountPoint);
    setStatus('Secure payment form loaded.');
  } catch {
    setStatus('The secure payment form could not be loaded. Please return to the cart and try again.', true);
  }
};

mountEmbeddedCheckout();

const commerceError = document.querySelector('[data-commerce-error]');
commerceError?.focus();

document.querySelectorAll('[data-signage]').forEach((configurator) => {
  const canvas = configurator.querySelector('[data-signage-canvas]');
  const context = canvas.getContext('2d');
  const status = configurator.querySelector('[data-signage-status]');
  if (!context) {
    status.textContent = 'Live preview is unavailable in this browser. Please contact us to discuss your sign.';
    return;
  }
  const image = configurator.querySelector('[data-signage-image]');
  const empty = configurator.querySelector('[data-signage-empty]');
  const stand = configurator.querySelector('[data-signage-stand]');
  const title = configurator.querySelector('#signage-title');
  const font = configurator.querySelector('#signage-font');
  const destination = configurator.querySelector('#signage-destination');
  const urlStatus = configurator.querySelector('#signage-url-status');
  const logoInput = configurator.querySelector('#signage-logo');
  const logoStatus = configurator.querySelector('#signage-logo-status');
  const clearLogo = configurator.querySelector('[data-signage-clear]');
  const fonts = { rye: '"Rye", Georgia, serif', arial: 'Arial, sans-serif', georgia: 'Georgia, serif' };
  let config;
  let selectedSize;
  let background = null;
  let backgroundPath = '';
  let backgroundState = '';
  let logo = null;
  let logoRevision = 0;
  let qr = null;

  const render = () => {
    if (!config) return;
    const { width, height, artwork } = config;
    if (canvas.width !== width || canvas.height !== height) {
      canvas.width = width;
      canvas.height = height;
    }
    context.fillStyle = '#292d30';
    context.fillRect(0, 0, width, height);
    if (background) context.drawImage(background, 0, 0, width, height);
    const withStand = stand.checked && !stand.disabled;
    const approximation = background
      ? 'Blank product background.'
      : backgroundState === 'loading'
        ? 'Loading background; showing plain slate approximation.'
        : backgroundState === 'error'
          ? 'Background unavailable; plain slate approximation.'
          : 'Plain slate approximation—not a photograph.';
    const message = selectedSize
      ? `${selectedSize.dataset.name}. ${approximation}${withStand && !config.stand_background ? ' Stand selected, not pictured.' : ''}`
      : 'No slate sizes are currently available.';
    if (status.textContent !== message) status.textContent = message;
    canvas.setAttribute('aria-label', `${message} Title: ${title.value || 'none'}. ${qr ? 'QR code for ' + destination.value.trim() + '.' : 'No QR code.'} ${logo ? 'Local logo shown.' : 'No logo.'}`);
    if (!selectedSize) return;

    const x = artwork.x * width;
    const y = artwork.y * height;
    const w = artwork.width * width;
    const h = artwork.height * height;
    context.save();
    context.beginPath();
    context.rect(x, y, w, h);
    context.clip();
    const heading = title.value.trim();
    const titleHeight = heading ? h * 0.22 : 0;
    if (heading) {
      let fontSize = Math.min(titleHeight * 0.7, w * 0.12);
      context.font = `${fontSize}px ${fonts[font.value] || fonts.rye}`;
      const measured = context.measureText(heading).width;
      if (measured > w * 0.96) fontSize *= (w * 0.96) / measured;
      context.font = `${fontSize}px ${fonts[font.value] || fonts.rye}`;
      context.fillStyle = '#deded9';
      context.textAlign = 'center';
      context.textBaseline = 'middle';
      context.fillText(heading, x + w / 2, y + titleHeight / 2, w * 0.96);
    }
    const bodyY = y + titleHeight + (heading ? h * 0.04 : 0);
    const bodyHeight = h - (bodyY - y);
    const gap = w * 0.06;
    const cellWidth = logo && qr ? (w - gap) / 2 : w;
    if (logo) {
      const scale = Math.min(cellWidth / logo.width, bodyHeight / logo.height);
      const logoWidth = logo.width * scale;
      const logoHeight = logo.height * scale;
      context.drawImage(logo, x + (cellWidth - logoWidth) / 2, bodyY + (bodyHeight - logoHeight) / 2, logoWidth, logoHeight);
    }
    if (qr) {
      // Four light modules on every side form the mandatory QR quiet zone.
      // Integer pixels keep module edges crisp; artwork never overlaps the QR.
      const count = qr.getModuleCount();
      const moduleSize = Math.floor(Math.min(cellWidth, bodyHeight) / (count + 8));
      if (moduleSize > 0) {
        const edge = (count + 8) * moduleSize;
        const left = Math.round(x + (logo ? cellWidth + gap : 0) + (cellWidth - edge) / 2);
        const top = Math.round(bodyY + (bodyHeight - edge) / 2);
        context.fillStyle = '#deded9';
        context.fillRect(left, top, edge, edge);
        context.fillStyle = '#292d30';
        for (let row = 0; row < count; row++) {
          for (let col = 0; col < count; col++) {
            if (qr.isDark(row, col)) context.fillRect(left + (col + 4) * moduleSize, top + (row + 4) * moduleSize, moduleSize, moduleSize);
          }
        }
      }
    }
    context.restore();
  };

  const updateDestination = () => {
    qr = null;
    const value = destination.value.trim();
    let message = 'Enter a complete https:// or http:// URL to generate your QR code.';
    let invalid = false;
    if (value) {
      try {
        const url = new URL(value);
        if (!['http:', 'https:'].includes(url.protocol) || !/^https?:\/\//i.test(value) ||
            !url.hostname || url.username || url.password || /\s/.test(value) || value.length > 200 || url.href.length > 200) {
          throw new Error('Invalid destination');
        }
        if (typeof qrcode !== 'function') throw new Error('QR generator unavailable');
        // URL serialization percent-encodes Unicode, so Byte mode stays portable.
        qr = qrcode(0, 'M');
        qr.addData(url.href, 'Byte');
        qr.make();
        message = 'QR code updated. Scan it to check the destination before requesting your sign.';
      } catch {
        qr = null;
        invalid = true;
        message = typeof qrcode === 'function'
          ? 'Enter an http:// or https:// URL without spaces or sign-in credentials, at most 200 characters after encoding. No QR code is shown.'
          : 'The local QR generator could not load. Reload this page to try again. No QR code is shown.';
      }
    }
    destination.setAttribute('aria-invalid', String(invalid));
    destination.setCustomValidity(invalid ? message : '');
    urlStatus.textContent = message;
    render();
  };

  const updateSelection = () => {
    selectedSize = configurator.querySelector('[data-signage-size]:checked');
    config = selectedSize ? JSON.parse(selectedSize.dataset.config) : {
      width: 1200, height: 1200, background: '', stand_background: '',
      artwork: { x: 0.1, y: 0.1, width: 0.8, height: 0.8 },
    };
    const withStand = stand.checked && !stand.disabled;
    const src = selectedSize ? (withStand ? selectedSize.dataset.standImage : selectedSize.dataset.image) : '';
    image.hidden = true;
    image.removeAttribute('src');
    image.alt = `Saved photograph of ${selectedSize ? selectedSize.dataset.name : 'slate'} ${withStand ? 'with' : 'without'} wooden stand`;
    empty.hidden = Boolean(src);
    empty.textContent = 'No saved photograph is available for this configuration yet.';
    if (src) {
      image.src = src;
      image.hidden = false;
    }
    const nextPath = withStand ? (config.stand_background || config.background) : config.background;
    if (nextPath !== backgroundPath) {
      backgroundPath = nextPath;
      background = null;
      backgroundState = nextPath ? 'loading' : '';
      if (nextPath) {
        const pending = new Image();
        pending.onload = () => {
          if (backgroundPath !== nextPath) return;
          background = pending;
          backgroundState = 'ready';
          render();
        };
        pending.onerror = () => {
          if (backgroundPath !== nextPath) return;
          backgroundState = 'error';
          render();
        };
        pending.src = nextPath;
      }
    }
    render();
  };

  // Read raster headers before decoding, bounding decoded memory as well as bytes.
  const rasterDimensions = (buffer, type) => {
    const bytes = new Uint8Array(buffer);
    const view = new DataView(buffer);
    const tag = (offset, text) => [...text].every((char, index) => bytes[offset + index] === char.charCodeAt(0));
    if (type === 'image/png' && bytes.length >= 24 && bytes[0] === 137 && tag(1, 'PNG\r\n\x1a\n') && tag(12, 'IHDR')) {
      return [view.getUint32(16), view.getUint32(20)];
    }
    if (type === 'image/jpeg' && bytes[0] === 255 && bytes[1] === 216) {
      let offset = 2;
      while (offset + 4 < bytes.length) {
        if (bytes[offset++] !== 255) break;
        while (bytes[offset] === 255) offset++;
        const marker = bytes[offset++];
        if (marker === 217 || marker === 218) break;
        const length = view.getUint16(offset);
        if (length < 2 || offset + length > bytes.length) break;
        if ([192, 193, 194, 195, 197, 198, 199, 201, 202, 203, 205, 206, 207].includes(marker) && length >= 7) {
          return [view.getUint16(offset + 5), view.getUint16(offset + 3)];
        }
        offset += length;
      }
    }
    if (type === 'image/webp' && bytes.length >= 30 && tag(0, 'RIFF') && tag(8, 'WEBP')) {
      const uint24 = (offset) => bytes[offset] + (bytes[offset + 1] << 8) + (bytes[offset + 2] << 16);
      if (tag(12, 'VP8X')) return [uint24(24) + 1, uint24(27) + 1];
      if (tag(12, 'VP8 ') && bytes[23] === 157 && bytes[24] === 1 && bytes[25] === 42) {
        return [view.getUint16(26, true) & 16383, view.getUint16(28, true) & 16383];
      }
      if (tag(12, 'VP8L') && bytes[20] === 47) {
        const bits = view.getUint32(21, true);
        return [(bits & 16383) + 1, ((bits >>> 14) & 16383) + 1];
      }
    }
    throw new Error('Choose a valid PNG, JPEG, or WebP raster image.');
  };

  logoInput.addEventListener('change', async () => {
    const revision = ++logoRevision;
    const file = logoInput.files[0];
    logo = null;
    clearLogo.disabled = !file;
    render();
    if (!file) {
      logoStatus.textContent = 'No logo selected. Your file is never uploaded.';
      return;
    }
    logoStatus.textContent = 'Preparing your logo locally…';
    let bitmap;
    try {
      if (!['image/png', 'image/jpeg', 'image/webp'].includes(file.type)) throw new Error('Choose a PNG, JPEG, or WebP image, not an SVG or another file type.');
      if (file.size > 5 * 1024 * 1024) throw new Error('Choose a logo smaller than 5 MiB.');
      const [width, height] = rasterDimensions(await file.arrayBuffer(), file.type);
      if (!width || !height || width * height > 16000000 || Math.max(width, height) > 8192) {
        throw new Error('Choose a logo up to 16 megapixels and 8192 pixels per side.');
      }
      bitmap = await createImageBitmap(file);
      if (revision !== logoRevision) return;
      const processed = document.createElement('canvas');
      const scale = Math.min(1, 1024 / Math.max(bitmap.width, bitmap.height));
      processed.width = Math.max(1, Math.round(bitmap.width * scale));
      processed.height = Math.max(1, Math.round(bitmap.height * scale));
      const pixelsContext = processed.getContext('2d', { willReadFrequently: true });
      pixelsContext.drawImage(bitmap, 0, 0, processed.width, processed.height);
      const pixels = pixelsContext.getImageData(0, 0, processed.width, processed.height);
      let transparent = false;
      for (let i = 3; i < pixels.data.length; i += 4) {
        if (pixels.data[i] < 250) { transparent = true; break; }
      }
      for (let i = 0; i < pixels.data.length; i += 4) {
        const luminance = 0.2126 * pixels.data[i] + 0.7152 * pixels.data[i + 1] + 0.0722 * pixels.data[i + 2];
        const gray = transparent ? Math.round(170 + luminance * 0.22) : 222;
        if (!transparent) pixels.data[i + 3] = Math.round(pixels.data[i + 3] * (1 - luminance / 255));
        pixels.data[i] = pixels.data[i + 1] = pixels.data[i + 2] = gray;
      }
      pixelsContext.putImageData(pixels, 0, 0);
      logo = processed;
      logoStatus.textContent = `${file.name}: light-gray engraving preview. Processed only in this browser.`;
      logoInput.setAttribute('aria-invalid', 'false');
    } catch (error) {
      if (revision !== logoRevision) return;
      logoInput.value = '';
      clearLogo.disabled = true;
      logoInput.setAttribute('aria-invalid', 'true');
      logoStatus.textContent = error instanceof Error ? error.message : 'This logo could not be decoded. Choose another raster image.';
    } finally {
      bitmap?.close();
      if (revision === logoRevision) render();
    }
  });
  clearLogo.addEventListener('click', () => {
    logoRevision++;
    logo = null;
    logoInput.value = '';
    logoInput.setAttribute('aria-invalid', 'false');
    clearLogo.disabled = true;
    logoStatus.textContent = 'Logo cleared. Your file was not uploaded.';
    render();
    logoInput.focus();
  });
  image.addEventListener('error', () => {
    image.hidden = true;
    empty.hidden = false;
    empty.textContent = 'The saved photograph could not be loaded. Your live preview is unaffected.';
  });
  configurator.addEventListener('change', (event) => {
    if (event.target.matches('[data-signage-size], [data-signage-stand]')) updateSelection();
  });
  title.addEventListener('input', render);
  font.addEventListener('change', render);
  destination.addEventListener('input', updateDestination);
  updateSelection();
  updateDestination();
  document.fonts?.load('20px "Rye"').then(render).catch(() => {
    font.querySelector('[value="rye"]').textContent = 'Rye unavailable — Georgia fallback';
    render();
  });
});
