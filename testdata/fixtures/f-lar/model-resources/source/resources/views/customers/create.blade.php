<form method="POST" action="{{ route('customers.store') }}">
    @csrf
    <label for="name">Nombre</label>
    <input id="name" name="name" type="text" maxlength="100" required>
    <label for="email">Correo electrónico</label>
    <input id="email" name="email" type="email" required>
    <button type="submit">Guardar</button>
</form>
