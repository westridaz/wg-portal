<script setup>
import { RouterLink, RouterView, useRoute } from 'vue-router';
import {computed, getCurrentInstance, nextTick, onMounted, ref} from "vue";
import { authStore } from "./stores/auth";
import { securityStore } from "./stores/security";
import { settingsStore } from "@/stores/settings";
import { Notifications } from "@kyvg/vue3-notification";

const appGlobal = getCurrentInstance().appContext.config.globalProperties
const auth = authStore()
const sec = securityStore()
const settings = settingsStore()

const currentTheme = ref("auto")
const route = useRoute()
const navOpen = ref(false)

onMounted(async () => {
  console.log("Starting WireGuard Portal frontend...");

  // restore theme from localStorage
  switchTheme(getTheme());

  await sec.LoadSecurityProperties();
  await auth.LoadProviders();

  let wasLoggedIn = auth.IsAuthenticated;
  try {
    await auth.LoadSession();
    await settings.LoadSettings(); // only logs errors, does not throw

    console.log("WireGuard Portal session is valid");
  } catch (e) {
    if (wasLoggedIn) {
      console.log("WireGuard Portal invalid - logging out");
      await auth.Logout();
    }
  }

  console.log("WireGuard Portal ready!");
})

const switchLanguage = function (lang) {
  if (appGlobal.$i18n.locale !== lang) {
    localStorage.setItem('wgLang', lang);
    appGlobal.$i18n.locale = lang;
  }
}

const getTheme = function () {
  return localStorage.getItem('wgTheme') || 'auto';
}

const switchTheme = function (theme) {
  let bsTheme = theme;
  if (theme === 'auto') {
    bsTheme = window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  }

  currentTheme.value = theme;
  localStorage.setItem('wgTheme', theme);

  if (document.documentElement.getAttribute('data-bs-theme') !== bsTheme) {
    console.log("Switching theme to " + theme + " (" + bsTheme + ")");
    document.documentElement.setAttribute('data-bs-theme', bsTheme);
  }
}

const languageFlag = computed(() => {
  // `this` points to the component instance
  let lang = appGlobal.$i18n.locale.toLowerCase();
  if (!appGlobal.$i18n.availableLocales.includes(lang)) {
    lang = appGlobal.$i18n.fallbackLocale;
  }
  const langMap = {
    en: "us",
    pt: "pt",
    uk: "ua",
    zh: "cn",
    ko: "kr",
    es: "es",

  };
  return "fi-" + (langMap[lang] || lang);
})

const companyName = ref(WGPORTAL_SITE_COMPANY_NAME);
const wgVersion = ref(WGPORTAL_VERSION);
const currentYear = ref(new Date().getFullYear())
const webBasePath = ref(WGPORTAL_BASE_PATH);

const userDisplayName = computed(() => {
  let displayName = "Unknown";
  if (auth.IsAuthenticated) {
    if (auth.User.Firstname === "" && auth.User.Lastname === "") {
      displayName = auth.User.Identifier;
    } else if (auth.User.Firstname === "" && auth.User.Lastname !== "") {
      displayName = auth.User.Lastname;
    } else if (auth.User.Firstname !== "" && auth.User.Lastname === "") {
      displayName = auth.User.Firstname;
    } else if (auth.User.Firstname !== "" && auth.User.Lastname !== "") {
      displayName = auth.User.Firstname + " " + auth.User.Lastname;
    }
  }

  return displayName;
})

const userInitial = computed(() => {
  const name = userDisplayName.value.trim();
  return name ? name.charAt(0) : "?";
})

// page title in the header breadcrumb, taken from the menu labels
const routeTitleKeys = {
  home: 'menu.home',
  login: 'menu.login',
  interfaces: 'menu.interfaces',
  users: 'menu.users',
  profile: 'menu.profile',
  settings: 'menu.settings',
  audit: 'menu.audit',
  'key-generator': 'menu.keygen',
  'ip-calculator': 'menu.calculator',
}
const routeTitleKey = computed(() => routeTitleKeys[route.name] || null)

// follow the system theme live while "auto" is selected
if (window.matchMedia) {
  window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
    if (currentTheme.value === 'auto') {
      document.documentElement.setAttribute('data-bs-theme',
        window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
    }
  });
}
</script>

<template>
  <notifications :duration="3000" :ignore-duplicates="true" position="top right" />

  <div class="aa-layout" :class="{ 'nav-open': navOpen }">
    <!-- Mobile top bar -->
    <div class="aa-mobile-top">
      <button class="aa-hamburger" type="button" aria-label="Toggle navigation" @click="navOpen = !navOpen">
        <i class="fa-solid fa-bars"></i>
      </button>
      <span class="aa-brand-icon"><i class="fa-solid fa-shield-halved"></i></span>
      <span>{{ companyName }}</span>
    </div>
    <div class="aa-overlay" @click="navOpen = false"></div>

    <!-- Sidebar -->
    <aside class="aa-sidebar" @click="(e) => { if (e.target.closest('a.aa-nav-item')) navOpen = false }">
      <RouterLink class="aa-brand" :to="{ name: 'home' }">
        <span class="aa-brand-icon"><i class="fa-solid fa-shield-halved"></i></span>
        <span class="aa-brand-text">
          <span class="aa-brand-name">{{ companyName }}</span>
          <span class="aa-brand-sub">WireGuard VPN portal</span>
        </span>
      </RouterLink>

      <nav class="aa-nav">
        <RouterLink :to="{ name: 'home' }" class="aa-nav-item"><i class="fa-solid fa-house aa-nav-icon"></i>{{ $t('menu.home') }}</RouterLink>
        <RouterLink v-if="auth.IsAuthenticated && auth.IsAdmin" :to="{ name: 'interfaces' }" class="aa-nav-item"><i class="fa-solid fa-network-wired aa-nav-icon"></i>{{ $t('menu.interfaces') }}</RouterLink>
        <RouterLink v-if="auth.IsAuthenticated && auth.IsAdmin" :to="{ name: 'users' }" class="aa-nav-item"><i class="fa-solid fa-users aa-nav-icon"></i>{{ $t('menu.users') }}</RouterLink>
        <RouterLink :to="{ name: 'key-generator' }" class="aa-nav-item"><i class="fa-solid fa-key aa-nav-icon"></i>{{ $t('menu.keygen') }}</RouterLink>
        <RouterLink :to="{ name: 'ip-calculator' }" class="aa-nav-item"><i class="fa-solid fa-calculator aa-nav-icon"></i>{{ $t('menu.calculator') }}</RouterLink>

        <template v-if="auth.IsAuthenticated">
          <div class="aa-nav-sep"></div>
          <RouterLink :to="{ name: 'profile' }" class="aa-nav-item"><i class="fa-solid fa-user aa-nav-icon"></i>{{ $t('menu.profile') }}</RouterLink>
          <RouterLink v-if="auth.IsAdmin || !settings.Setting('ApiAdminOnly') || settings.Setting('WebAuthnEnabled')" :to="{ name: 'settings' }" class="aa-nav-item"><i class="fa-solid fa-gears aa-nav-icon"></i>{{ $t('menu.settings') }}</RouterLink>
          <RouterLink v-if="auth.IsAdmin" :to="{ name: 'audit' }" class="aa-nav-item"><i class="fa-solid fa-file-shield aa-nav-icon"></i>{{ $t('menu.audit') }}</RouterLink>
        </template>
      </nav>

      <div class="aa-sidebar-footer">
        <div v-if="auth.IsAuthenticated" class="dropup">
          <button class="aa-user-card" type="button" data-bs-toggle="dropdown" aria-expanded="false">
            <span class="aa-avatar">{{ userInitial }}</span>
            <span class="aa-user-text">
              <span class="aa-user-name">{{ userDisplayName }}</span>
              <span class="aa-user-role">{{ auth.IsAdmin ? 'Admin' : 'User' }}</span>
            </span>
            <i class="fa-solid fa-chevron-up aa-chev"></i>
          </button>
          <div class="dropdown-menu">
            <RouterLink :to="{ name: 'profile' }" class="dropdown-item"><i class="fas fa-user"></i> {{ $t('menu.profile') }}</RouterLink>
            <div class="dropdown-divider"></div>
            <a class="dropdown-item" href="#" @click.prevent="auth.Logout"><i class="fas fa-sign-out-alt"></i> {{ $t('menu.logout') }}</a>
          </div>
        </div>
        <RouterLink v-else :to="{ name: 'login' }" class="aa-user-card">
          <span class="aa-avatar"><i class="fa-solid fa-right-to-bracket"></i></span>
          <span class="aa-user-text"><span class="aa-user-name">{{ $t('menu.login') }}</span></span>
        </RouterLink>
      </div>
    </aside>

    <!-- Main column -->
    <main class="aa-main">
      <header class="aa-top">
        <div class="aa-crumbs">
          <span class="aa-crumb-root">{{ companyName }}</span>
          <template v-if="routeTitleKey">
            <i class="fa-solid fa-chevron-right fa-xs"></i>
            <span class="aa-crumb-current">{{ $t(routeTitleKey) }}</span>
          </template>
        </div>

        <div class="aa-tools">
          <div class="aa-seg" role="group" aria-label="Theme">
            <button type="button" class="aa-seg-btn" :class="{ on: currentTheme === 'auto' }" title="System" aria-label="System theme" @click="switchTheme('auto')"><i class="fa-solid fa-circle-half-stroke"></i></button>
            <button type="button" class="aa-seg-btn" :class="{ on: currentTheme === 'light' }" title="Light" aria-label="Light theme" @click="switchTheme('light')"><i class="fa-solid fa-sun"></i></button>
            <button type="button" class="aa-seg-btn" :class="{ on: currentTheme === 'dark' }" title="Dark" aria-label="Dark theme" @click="switchTheme('dark')"><i class="fa-solid fa-moon"></i></button>
          </div>

          <div class="dropdown">
            <button class="aa-tool-btn" type="button" data-bs-toggle="dropdown" aria-expanded="false" :aria-label="$t('menu.lang')">
              <span :class="languageFlag" class="fi"></span>
              <span>{{ $i18n.locale.toUpperCase() }}</span>
            </button>
            <div class="dropdown-menu dropdown-menu-end">
              <a class="dropdown-item" href="#" @click.prevent="switchLanguage('de')"><span class="fi fi-de"></span> Deutsch</a>
              <a class="dropdown-item" href="#" @click.prevent="switchLanguage('en')"><span class="fi fi-us"></span> English</a>
              <a class="dropdown-item" href="#" @click.prevent="switchLanguage('es')"><span class="fi fi-es"></span> Español</a>
              <a class="dropdown-item" href="#" @click.prevent="switchLanguage('fr')"><span class="fi fi-fr"></span> Français</a>
              <a class="dropdown-item" href="#" @click.prevent="switchLanguage('ko')"><span class="fi fi-kr"></span> 한국어</a>
              <a class="dropdown-item" href="#" @click.prevent="switchLanguage('pt')"><span class="fi fi-pt"></span> Português</a>
              <a class="dropdown-item" href="#" @click.prevent="switchLanguage('ru')"><span class="fi fi-ru"></span> Русский</a>
              <a class="dropdown-item" href="#" @click.prevent="switchLanguage('uk')"><span class="fi fi-ua"></span> Українська</a>
              <a class="dropdown-item" href="#" @click.prevent="switchLanguage('vi')"><span class="fi fi-vi"></span> Tiếng Việt</a>
              <a class="dropdown-item" href="#" @click.prevent="switchLanguage('zh')"><span class="fi fi-cn"></span> 中文</a>
            </div>
          </div>
        </div>
      </header>

      <div class="aa-content">
        <RouterView />
      </div>

      <footer class="aa-footer">
        <span>Copyright © {{ companyName }} {{ currentYear }}</span>
        <span v-if="auth.IsAuthenticated">WireGuard Portal {{ wgVersion }}</span>
      </footer>
    </main>
  </div>
</template>
