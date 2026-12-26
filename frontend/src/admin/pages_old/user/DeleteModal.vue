<template lang="pug">
  .modal-form
    .header Удалить пользователя?
    .footer
      .btn.accent(@click="onSave") Удалить
      .btn.success(@click="onCancel") Отменить
</template>

<script>
  import Service from '../../../service'
  import LoadingMixin from 'mixins/loading'

  export default {
    name: 'modal-user-delete',
    props: {
      userID: {type: Number, required: true}
    },
    mixins: [LoadingMixin],
    methods: {
      onCancel() {
        this.$emit('close')
      },
      onSave() {
        this.$loading(Service.userDelete(this.userID))
          .then(() => this.$emit('success'))
          .catch(err => this.$toastHTTPError(err))
      }
    }
  }
</script>
