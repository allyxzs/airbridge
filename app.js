// AirBridge — interface interactions
document.addEventListener('DOMContentLoaded', () => {
  const menuButton = document.getElementById('mobileMenu');
  const sidebar = document.querySelector('.sidebar');

  if (menuButton && sidebar) {
    menuButton.addEventListener('click', () => sidebar.classList.toggle('open'));
  }

  const syncButton = document.getElementById('syncButton');
  const toast = document.getElementById('toast');
  let toastTimer;

  if (syncButton && toast) {
    syncButton.addEventListener('click', () => {
      toast.textContent = 'Network sync queued';
      toast.classList.add('show');
      clearTimeout(toastTimer);
      toastTimer = setTimeout(() => toast.classList.remove('show'), 2400);
    });
  }
});
