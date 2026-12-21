<template>
  <main class="pt-not-found">
    <section>
      <div aria-hidden="true">404</div>
      <h1>{{ t('errors.pageNotFound') }}</h1>
      <p>{{ t('common.missingPage') }}</p>
      <nav>
        <button @click="goBack" class="btn btn-secondary">
          <Icon name="arrowLeft" size="md" class="mr-2" />{{ t('common.back') }}
        </button>
        <router-link to="/home" class="btn btn-primary">
          <Icon name="home" size="md" class="mr-2" />{{ t('common.returnHome') }}
        </router-link>
      </nav>
    </section>
  </main>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
const router = useRouter()

function goBack(): void {
  if (window.history.state?.back) router.back()
  else void router.replace('/home')
}
</script>
