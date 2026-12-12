@extends('layouts.app')
@section('title', 'Editar cliente')
@section('content')
<h1>Editar cliente</h1>
<form method="POST" action="{{ route('customers.update', $customer) }}">
    @csrf
    @method('PUT')
    <label for="name">Nombre</label>
    <input id="name" name="name" type="text" maxlength="100" value="{{ old('name', $customer->name) }}" required>
    <label for="email">Correo electrónico</label>
    <input id="email" name="email" type="email" value="{{ old('email', $customer->email) }}" required>
    <button type="submit">Guardar</button>
</form>
@if ($errors->any())
<ul role="alert">
    @foreach ($errors->all() as $error)
        <li>{{ $error }}</li>
    @endforeach
</ul>
@endif
@endsection
