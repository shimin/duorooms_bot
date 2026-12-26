<template lang="pug">
  .modal-form
    .header Задать новый пароль
    .body(@keydown.enter="onSave")
      password-field(v-model="newPassword.value" :error="newPassword.error" required label="Новый пароль (от 8 символов)")
      password-field(v-model="repeatPassword.value" :error="repeatPassword.error" required label="Повторите пароль")
    .footer
      .btn.success(@click="onSave") Обновить
      .btn.accent(@click="onCancel") Отменить
</template>

<script>
  import Service from '../../../service'
  import LoadingMixin from 'mixins/loading'

  import Fields from '../../../components/fields'

  export default {
    name: 'modal-user-password',
    props: {
      userID: {type: Number, required: true}
    },
    mixins: [LoadingMixin],
    components: {...Fields},
    data() {
      return {
        newPassword: {
          value: '',
          error: ''
        },
        repeatPassword: {
          value: '',
          error: ''
        }
      }
    },
    methods: {
      onCancel() {
        this.$emit('close')
      },
      onSave() {
        this.newPassword.error = ''
        this.repeatPassword.error = ''
        if (!this.newPassword.value.trim()) return
        if (this.newPassword.value.length < 8)
          return (this.newPassword.error = 'Новый пароль слишком короткий')
        if (this.newPassword.value != this.repeatPassword.value)
          return (this.repeatPassword.error = 'Повторите пароль')
        this.$loading(Service.userUpdatePassword(this.userID, this.newPassword.value))
          .then(() => this.$emit('success'))
          .catch(err => this.$toastHTTPError(err))
      }
    }
  }
</script>
