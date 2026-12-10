// Script of the /migrate page, loaded from a file: the Content-Security-Policy
// allows no inline script.

var pollIntervalMs = 5000;
var pollTimer = null;

function startPolling() {
  stopPolling();
  pollTimer = setInterval(function() {
    checkStatusAndAct().catch(function() { /* network blip — keep polling */ });
  }, pollIntervalMs);
}

function stopPolling() {
  if (pollTimer !== null) {
    clearInterval(pollTimer);
    pollTimer = null;
  }
}

// Fetch /api/migrate/status once and react to its state.
// Returns a promise that resolves after the side-effect (redirect / render) runs.
function checkStatusAndAct() {
  return fetch('/api/migrate/status')
    .then(function(res) {
      // Gate 1 redirects /api/migrate/status to /db-error when DB is down;
      // fetch follows the redirect and we land on HTML, not JSON.
      var ct = res.headers.get('content-type') || '';
      if (!ct.includes('application/json')) {
        window.location.reload();
        return null;
      }
      return res.json();
    })
    .then(function(data) {
      if (!data) return;
      if (data.state === 'ready') {
        window.location.href = '/';
      } else if (data.state === 'migration_refused') {
        stopPolling();
        return; // page already shows the refusal; nothing to poll
      } else if (data.state === 'migration_failed') {
        showFailure(data.error);
      }
    });
}

function showFailure(message) {
  var btn = document.getElementById('btn');
  var status = document.getElementById('status');
  status.textContent = 'Migration failed: ' + (message || 'unknown error');
  status.className = 'meta meta--error';
  btn.disabled = false;
  btn.textContent = 'Retry';
}

function showSuccess() {
  var btn = document.getElementById('btn');
  var status = document.getElementById('status');
  status.textContent = 'Migrations complete — click Continue to proceed';
  status.className = 'meta meta--success';
  btn.textContent = 'Continue';
  btn.onclick = function() {
    btn.disabled = true;
    checkStatusAndAct()
      .then(function() { startPolling(); })
      .catch(function() {
        // Verification failed. The only recovery is a page refresh
        // (the status message says so), so leave the button disabled
        // rather than re-enabling a "Continue" that would just re-run
        // the same failing check.
        status.textContent = 'Could not verify migration status. Refresh to retry.';
        status.className = 'meta meta--error';
      });
  };
  btn.disabled = false;
}

function runMigrations() {
  stopPolling();
  var btn = document.getElementById('btn');
  var log = document.getElementById('log');
  var status = document.getElementById('status');

  btn.disabled = true;
  btn.textContent = 'Run Migrations';
  log.textContent = '';
  log.classList.add('visible');
  status.textContent = 'Running migrations…';
  status.className = 'meta';

  fetch('/api/migrate/run', { method: 'POST' })
    .then(function(res) {
      if (!res.ok) {
        throw new Error('Failed to start migration (HTTP ' + res.status + ')');
      }
      var es = new EventSource('/api/migrate/progress');
      // Sentinel so es.onerror can distinguish a normal close (after the
      // 'complete' event) from a real connection failure. Browsers fire
      // an error event whenever an EventSource is closed.
      var completed = false;

      es.onmessage = function(e) {
        log.textContent += e.data + '\n';
        log.scrollTop = log.scrollHeight;
      };

      es.addEventListener('complete', function() {
        completed = true;
        es.close();
        showSuccess();
      });

      es.onerror = function() {
        if (completed) return; // normal close after a 'complete' event
        es.close();
        status.textContent = 'Connection lost. Check logs and refresh to retry.';
        status.className = 'meta meta--error';
        btn.disabled = false;
      };
    })
    .catch(function(err) {
      status.textContent = err.message;
      status.className = 'meta meta--error';
      btn.disabled = false;
    });
}

// On page load: immediate status check (so a previously-failed state is
// shown without waiting for the first 5s tick), then start the poll.
checkStatusAndAct().catch(function() {}).then(function() { startPolling(); });

// The button exists only while migrations can run. onclick, not
// addEventListener: showSuccess replaces the handler.
var runButton = document.getElementById('btn');
if (runButton) {
  runButton.onclick = runMigrations;
}
