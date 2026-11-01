@extends('layouts.app')
@section('title', 'Nuevo cliente')
@section('content')
<h1>Nuevo cliente</h1>
<form method="POST" action="{{ route('customers.store') }}">
    @csrf
    <label for="name">Nombre</label>
    <input id="name" name="name" type="text" maxlength="100" required>
    <label for="email">Correo electrónico</label>
    <input id="email" name="email" type="email" required>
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
