(function () {
  const renderers = new WeakMap();
  let nextMenuId = 0;
  let onlineOnly = true;
  function setOnlineOnly(value) {
    onlineOnly = value;
    refreshAll();
    document.dispatchEvent(new CustomEvent('nethera-device-filter'));
  }

  function enhanceSelect(select) {
    if (!select) return;
    if (select.dataset.netheraSelect === 'ready') {
      renderers.get(select)?.();
      return;
    }
    select.dataset.netheraSelect = 'ready';

    const wrapper = document.createElement('div');
    wrapper.className = 'nethera-select';
    select.parentNode.insertBefore(wrapper, select);
    wrapper.appendChild(select);

    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'nethera-select-button';
    const menu = document.createElement('div');
    menu.className = 'nethera-select-menu';
    menu.setAttribute('role', 'listbox');
    menu.id = `nethera-select-menu-${++nextMenuId}`;
    button.setAttribute('role', 'combobox');
    button.setAttribute('aria-haspopup', 'listbox');
    button.setAttribute('aria-controls', menu.id);
    button.setAttribute('aria-expanded', 'false');
    select.tabIndex = -1;
    select.setAttribute('aria-hidden', 'true');
    const tools = document.createElement('div');
    tools.className = 'nethera-select-tools';
    const search = document.createElement('input');
    search.type = 'search';
    search.placeholder = 'Gerät suchen …';
    search.setAttribute('aria-label', 'Gerät nach Name, IP- oder MAC-Adresse suchen');
    const online = document.createElement('button');
    online.type = 'button';
    online.textContent = 'Online';
    online.setAttribute('aria-pressed', 'true');
    const all = document.createElement('button'); all.type='button'; all.textContent='Alle Geräte';
    const filters = document.createElement('div'); filters.className='device-filter-buttons'; filters.setAttribute('role','group'); filters.setAttribute('aria-label','Angezeigte Geräte'); filters.append(all,online);
    tools.append(search);
    if (!document.getElementById('onlineDeviceFilter')) tools.append(filters);
    wrapper.append(button, tools, menu);
    function filterOptions() {
      const deviceSelect = select.dataset.deviceSelect === 'true';
      tools.hidden = !deviceSelect;
      online.setAttribute('aria-pressed', String(onlineOnly));
      all.setAttribute('aria-pressed', String(!onlineOnly));
      const query = search.value.trim().toLocaleLowerCase();
      let visible = 0;
      menu.querySelectorAll('.nethera-select-option').forEach((item, index) => {
        const option = select.options[index];
        item.hidden = deviceSelect && ((onlineOnly && option.dataset.online !== 'true')
          || !(option.textContent + ' ' + (option.dataset.search || '')).toLocaleLowerCase().includes(query));
        if (!item.hidden) visible++;
      });
      menu.querySelector('.nethera-select-empty')?.remove();
      if (!visible) {
        const empty = document.createElement('div');
        empty.className = 'nethera-select-empty';
        empty.setAttribute('role', 'status');
        empty.textContent = 'Keine passenden Geräte';
        menu.append(empty);
      }
    }
    tools.addEventListener('click', event => event.stopPropagation());
    search.addEventListener('input', filterOptions);
    online.addEventListener('click', () => {
      setOnlineOnly(true);
    });

    all.addEventListener('click', () => setOnlineOnly(false));

    function selectedOption() {
      return select.options[select.selectedIndex];
    }

    function render() {
      if (select.dataset.deviceSelect === 'true' && onlineOnly && selectedOption()?.dataset.online !== 'true' && select.selectedIndex !== -1) {
        select.selectedIndex = -1;
        queueMicrotask(() => select.dispatchEvent(new Event('change', { bubbles: true })));
      }
      const selected = selectedOption();
      button.textContent = selected?.textContent || 'Auswählen';
      button.disabled = select.disabled;
      search.disabled = select.disabled;
      online.disabled = select.disabled;
      all.disabled = select.disabled;
      button.setAttribute('aria-required', String(select.required));
      button.setAttribute('aria-invalid', String(select.required && !select.value));
      const label = select.getAttribute('aria-label') || select.labels?.[0]?.querySelector('span')?.textContent || '';
      if (label) button.setAttribute('aria-label', `${label}: ${selected?.textContent || 'Auswählen'}`);
      menu.setAttribute('aria-label', label || 'Auswahl');
      if (select.disabled) close();
      menu.innerHTML = '';
      Array.from(select.options).forEach(option => {
        const optionButton = document.createElement('button');
        optionButton.className = `nethera-select-option ${option.selected ? 'selected' : ''}`;
        optionButton.type = 'button';
        optionButton.role = 'option';
        optionButton.tabIndex = -1;
        optionButton.setAttribute('aria-selected', String(option.selected));
        optionButton.dataset.value = option.value;
        optionButton.disabled = option.disabled;
        optionButton.textContent = option.textContent;
        menu.appendChild(optionButton);
      });
      filterOptions();
    }

    function close() {
      wrapper.classList.remove('open');
      button.setAttribute('aria-expanded', 'false');
    }

    button.addEventListener('click', event => {
      event.stopPropagation();
      document.querySelectorAll('.nethera-select.open').forEach(item => {
        if (item !== wrapper) { item.classList.remove('open'); item.querySelector('[role=combobox]')?.setAttribute('aria-expanded', 'false'); }
      });
      wrapper.classList.toggle('open');
      button.setAttribute('aria-expanded', String(wrapper.classList.contains('open')));
      if (wrapper.classList.contains('open') && select.dataset.deviceSelect === 'true') {
        search.value = ''; filterOptions(); search.focus();
      }
    });

    menu.addEventListener('click', event => {
      const optionButton = event.target.closest('.nethera-select-option');
      if (!optionButton || optionButton.disabled) return;
      const option = Array.from(select.options).find(item => item.value === optionButton.dataset.value);
      if (!option) return;
      select.value = option.value;
      select.dispatchEvent(new Event('change', { bubbles: true }));
      render();
      close();
      button.focus();
    });

    wrapper.addEventListener('keydown', event => {
      const options = [...menu.querySelectorAll('button:not(:disabled):not([hidden])')];
      if (event.key === 'Escape') {
        event.preventDefault(); close(); button.focus(); return;
      }
      if (event.key === 'Tab') return;
      if (event.target === search && event.key === 'Enter') {
        event.preventDefault(); options[0]?.click(); return;
      }
      if (event.target === search && ['Home', 'End'].includes(event.key)) return;
      if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key) || !options.length) return;
      event.preventDefault();
      wrapper.classList.add('open'); button.setAttribute('aria-expanded', 'true');
      const index = options.indexOf(document.activeElement);
      const next = event.key === 'Home' ? 0 : event.key === 'End' ? options.length - 1
        : index < 0 ? Math.max(0, options.findIndex(option => option.getAttribute('aria-selected') === 'true'))
        : (index + (event.key === 'ArrowDown' ? 1 : -1) + options.length) % options.length;
      options[next].focus();
    });
    wrapper.addEventListener('focusout', event => {
      if (!wrapper.contains(event.relatedTarget)) close();
    });
    select.addEventListener('invalid', event => {
      event.preventDefault(); button.focus();
    });
    select.addEventListener('change', render);
    new MutationObserver(render).observe(select, { childList: true, subtree: true, attributes: true });
    renderers.set(select, render);
    render();
  }

  function enhanceAll(root = document) {
    root.querySelectorAll('select').forEach(enhanceSelect);
  }

  function refreshAll(root = document) {
    root.querySelectorAll('select').forEach(select => renderers.get(select)?.());
  }

  document.addEventListener('click', () => {
    document.querySelectorAll('.nethera-select.open').forEach(item => { item.classList.remove('open'); item.querySelector('[role=combobox]')?.setAttribute('aria-expanded', 'false'); });
  });

  document.addEventListener('DOMContentLoaded', () => {
    enhanceAll();
    new MutationObserver(mutations => {
      mutations.forEach(mutation => {
        mutation.addedNodes.forEach(node => {
          if (node.nodeType !== 1) return;
          if (node.matches?.('select')) enhanceSelect(node);
          enhanceAll(node);
        });
      });
    }).observe(document.body, { childList: true, subtree: true });
  });

  function deviceOptions(select, devices) {
    const previous = select.value;
    select.dataset.deviceSelect = 'true';
    select.required = true;
    const connected = new Set(NetheraApi.onlineDevices({ devices }));
    select.replaceChildren(...devices.map(device => {
      const option = document.createElement('option');
      option.value = String(device.id || device.macAddress || device.hostname || '');
      option.dataset.online = String(connected.has(device));
      option.dataset.search = [device.ipAddress, device.macAddress].filter(Boolean).join(' ');
      option.textContent = `${device.hostname || 'Unbekanntes Gerät'} · ${device.ipAddress || device.macAddress || 'ohne Adresse'} · ${connected.has(device) ? 'Online' : 'Offline'}`;
      return option;
    }));
    if ([...select.options].some(option => option.value === previous)) select.value = previous;
  }
  window.NetheraSelect = { enhanceAll, refreshAll, deviceOptions, setOnlineOnly, get onlineOnly() { return onlineOnly; } };
})();
