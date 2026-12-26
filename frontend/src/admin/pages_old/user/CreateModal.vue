<template lang="pug">
  .modal-form.user-edit-modal
    .header Новый пользователь
    .body(@keydown.enter="onSave")
      text-field(v-model="username.value" :error="username.error" required label="Пользователь")
      password-field(v-model="password.value" :error="password.error" required label="Пароль")
      text-field(v-model="name.value" :error="name.error" required label="Имя")
      .permissions
        label Права пользователя
        .group(v-for="group in permissionGroups" :key="group.name")
          label {{group.name}}
          .item(v-for="item in group.items" :key="item.key"
                :class="{ selected: hasPermission(item.key) }"
                @click="onPermission(item.key)") {{item.name}}
    .footer
      .btn.success(@click="onSave") Добавить
      .btn.accent(@click="onCancel") Отменить
</template>

<script>
  import Service from '../../../service'

  import LoadingMixin from 'mixins/loading'

  import Fields from '../../../components/fields'

  export default {
    name: 'modal-user-create',
    mixins: [LoadingMixin],
    components: {...Fields},
    data() {
      return {
        username: {value: '', error: ''},
        password: {value: '', error: ''},
        name: {value: '', error: ''},
        permissions: [],
        permissionGroups: Permissions.groups
      }
    },
    methods: {
      onCancel() {
        this.$emit('close')
      },
      onSave() {
        this.username.error = ''
        this.password.error = ''
        this.name.error = ''
        if (!this.username.value.trim()) return (this.username.error = 'Обязательное поле')
        if (!this.password.value.trim()) return (this.password.error = 'Обязательное поле')
        if (!this.name.value.trim()) return (this.name.error = 'Обязательное поле')
        const form = {
          username: this.username.value,
          password: this.password.value,
          name: this.name.value,
          permissions: this.permissions,
          avatar_url: ''
        }
        this.$loading(Service.userCreate(form))
          .then(() => this.$emit('success'))
          .catch(err => {
            if (err.response && err.response.status == 409)
              return (this.username.error = 'Имя уже занято')
            this.$toastHTTPError(err)
          })
      },
      hasPermission(key) {
        return this.permissions.includes(key)
      },
      onPermission(key) {
        const idx = this.permissions.findIndex(v => v == key)
        if (idx == -1) return this.permissions.push(key)
        this.permissions.splice(idx, 1)
      }
    }
  }
</script>
