/* ProjectHub LAN Micro-interactions Live Preview Engine (file:// compatible)
 * Implements Style #16 interactive tactile feedback across all static mockups:
 * 1. Tab / segmented view switching
 * 2. Task checkbox spring pop toggle
 * 3. Spring switch toggle
 * 4. 3-state submit button (Idle -> Spinner Loading -> Green Check Pop)
 */
(function () {
  if (window.location.search.indexOf('embed=1') !== -1) {
    document.body.classList.add('is-embedded');
  }

  var CHECK_SVG = '<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 6 9 17l-5-5"/></svg>';

  document.addEventListener('click', function (e) {
    /* 1. Tab switching */
    var tabBtn = e.target.closest('[data-tab-group][data-tab-target]');
    if (tabBtn) {
      var group = tabBtn.getAttribute('data-tab-group');
      var target = tabBtn.getAttribute('data-tab-target');
      document.querySelectorAll('[data-tab-group="' + group + '"][data-tab-target]').forEach(function (el) {
        el.classList.toggle('is-active', el === tabBtn);
        el.setAttribute('aria-selected', el === tabBtn ? 'true' : 'false');
      });
      document.querySelectorAll('[data-tab-panel-group="' + group + '"]').forEach(function (panel) {
        panel.classList.toggle('is-hidden', panel.getAttribute('data-tab-panel') !== target);
      });
      return;
    }

    /* 2. Filter pill active toggle */
    var pill = e.target.closest('.filter-controls .filter-pill');
    if (pill) {
      var parent = pill.closest('.filter-controls');
      parent.querySelectorAll('.filter-pill').forEach(function (p) {
        p.classList.toggle('is-active', p === pill);
      });
      return;
    }

    /* 3. Interactive Task Checkbox spring pop */
    var cb = e.target.closest('button.checkbox');
    if (cb) {
      var nowChecked = !cb.classList.contains('checkbox--checked');
      cb.classList.toggle('checkbox--checked', nowChecked);
      cb.setAttribute('aria-pressed', nowChecked ? 'true' : 'false');
      cb.innerHTML = nowChecked ? CHECK_SVG : '';
      var row = cb.closest('.task-row');
      if (row) row.classList.toggle('task-row--done', nowChecked);
      return;
    }

    /* 4. Spring Switch toggle */
    var sw = e.target.closest('.switch-btn');
    if (sw) {
      var next = sw.getAttribute('aria-checked') !== 'true';
      sw.setAttribute('aria-checked', String(next));
      return;
    }

    /* 5. Signature 3-state Submit Button feedback on modal/form primary buttons */
    var primaryBtn = e.target.closest('button.btn--primary:not(.is-disabled)');
    var opensDialog = primaryBtn && /^\s*(新建|新增)/.test(primaryBtn.textContent);
    if (primaryBtn && !opensDialog && !primaryBtn.hasAttribute('data-no-submit-demo')) {
      if (primaryBtn.classList.contains('is-loading') || primaryBtn.classList.contains('is-success')) return;
      var origHtml = primaryBtn.innerHTML;
      var origWidth = primaryBtn.offsetWidth;
      primaryBtn.style.minWidth = origWidth + 'px';
      primaryBtn.classList.add('is-loading');
      primaryBtn.setAttribute('aria-busy', 'true');
      setTimeout(function () {
        primaryBtn.classList.remove('is-loading');
        primaryBtn.classList.add('is-success');
        primaryBtn.innerHTML = CHECK_SVG + '<span>已保存</span>';
        setTimeout(function () {
          primaryBtn.classList.remove('is-success');
          primaryBtn.removeAttribute('aria-busy');
          primaryBtn.style.minWidth = '';
          primaryBtn.innerHTML = origHtml;
        }, 1400);
      }, 650);
    }
  });
})();
